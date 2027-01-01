package e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/onprs/OCS-Tiku/internal/app"
	"github.com/onprs/OCS-Tiku/internal/uiapp"
	"github.com/onprs/OCS-Tiku/internal/webui"
)

func waitText(t *testing.T, tester *ui.Tester, needle string) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		tester.Advance(15 * time.Millisecond)
		for _, text := range tester.Texts() {
			if strings.Contains(text, needle) {
				return
			}
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("等待界面文本 %q 超时，当前文本: %v", needle, tester.Texts())
}

// TestFullStackBackendAndNativeUI 验证真实后端、SQLite、OCS 答题接口与纯 Go 原生界面的完整闭环。
func TestFullStackBackendAndNativeUI(t *testing.T) {
	// 1. 启动模拟大模型 HTTP 端点
	fakeLLM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{
				"message": map[string]string{
					"content":           "<answer>A</answer>",
					"reasoning_content": "根据计算机网络基础，TCP 为面向连接协议。",
				},
			}},
			"usage": map[string]int{"prompt_tokens": 24, "completion_tokens": 11, "total_tokens": 35},
		})
	}))
	defer fakeLLM.Close()

	// 2. 启动真实 OCS-Tiku 核心运行时（真实 SQLite、配置与内置 WASM 资源）
	embedded, err := webui.FS()
	if err != nil {
		t.Fatal(err)
	}
	rt, err := app.Open(app.Options{
		DataDir: t.TempDir(),
		Listen:  "127.0.0.1:0",
		Assets:  embedded,
	})
	if err != nil {
		t.Fatal(err)
	}
	rt.StartBackground()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = rt.Close(ctx)
	})

	// 3. 通过真实 HTTP API 配置服务与回答模型，并模拟 OCS 油猴脚本发起一次真实答题请求
	client := uiapp.NewHTTPClient(rt.BaseURL())
	ctx := t.Context()
	if err := client.CreateService(ctx, "local-mock", uiapp.ServiceConfig{
		Name:     "本地测试服务",
		Protocol: "openai-chat",
		BaseURL:  fakeLLM.URL,
		APIKey:   "sk-local-test",
	}); err != nil {
		t.Fatalf("创建测试服务失败: %v", err)
	}
	settings, err := client.GetSettings(ctx)
	if err != nil {
		t.Fatalf("读取设置失败: %v", err)
	}
	ans := settings.Answer
	ans.Answer = uiapp.ModelConfig{Service: "local-mock", Model: "mock-gpt", Vision: "off", ToolCall: "off"}
	if err := client.UpdateAnswer(ctx, ans); err != nil {
		t.Fatalf("更新回答模型失败: %v", err)
	}

	reqBody, _ := json.Marshal(map[string]any{
		"title":   "下列哪项属于面向连接的传输层协议？",
		"options": "A. TCP\nB. UDP\nC. ICMP",
		"type":    "single",
	})
	httpClient := &http.Client{Transport: &http.Transport{Proxy: nil}}
	resp, err := httpClient.Post(rt.BaseURL()+"/api/search", "application/json", bytes.NewReader(reqBody))
	if err != nil {
		t.Fatalf("调用 /api/search 失败: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/api/search 状态异常: %d", resp.StatusCode)
	}
	var searchResp struct {
		Question string `json:"question"`
		Answer   string `json:"answer"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&searchResp); err != nil {
		t.Fatal(err)
	}
	if searchResp.Answer != "A" {
		t.Fatalf("答题结果异常: %+v", searchResp)
	}

	// 4. 启动纯 Go Native UI 连接真实后端，验证看板统计、记录详情与模型调用用量闭环展示
	application := uiapp.New(uiapp.Options{
		Client:         client,
		InitialPath:    "/",
		DisablePolling: true,
	})
	tester := ui.NewTester(application.View(), 1200, 820)
	defer tester.Close()

	waitText(t, tester, "累计 35 tokens")
	waitText(t, tester, "100%")

	if err := tester.Click("题库记录"); err != nil {
		t.Fatalf("切换题库记录页失败: %v", err)
	}
	waitText(t, tester, "下列哪项属于面向连接的传输层协议")
	if err := tester.Click("下列哪项属于面向连接的传输层协议？"); err != nil {
		t.Fatalf("打开题目详情失败: %v", err)
	}
	waitText(t, tester, "大模型提取答案")
	waitText(t, tester, "Token 24 / 11")
	waitText(t, tester, "TCP 为面向连接协议")

	if err := tester.Click("关闭"); err != nil {
		t.Fatalf("关闭详情弹窗失败: %v", err)
	}
	if err := tester.Click("系统设置"); err != nil {
		t.Fatalf("切换系统设置页失败: %v", err)
	}
	waitText(t, tester, "本地测试服务")

	// 5. 通过界面内置“测试答题”弹窗走完整真实 /api/search 闭环
	if err := tester.Click("数据看板"); err != nil {
		t.Fatalf("返回数据看板失败: %v", err)
	}
	waitText(t, tester, "测试答题")
	if err := tester.Click("测试答题"); err != nil {
		t.Fatalf("打开测试答题弹窗失败: %v", err)
	}
	waitText(t, tester, "示例单选题")
	if err := tester.Click("示例单选题"); err != nil {
		t.Fatalf("选择示例单选题失败: %v", err)
	}
	if err := tester.Click("开始测试"); err != nil {
		t.Fatalf("提交模拟测试失败: %v", err)
	}
	waitText(t, tester, "返回答案")
	if err := tester.Click("查看题库记录"); err != nil {
		t.Fatalf("从测试弹窗跳转题库记录失败: %v", err)
	}
	waitText(t, tester, "共 2 条记录")

	if u := tester.Untracked(); len(u) > 0 {
		t.Errorf("存在未追踪信号读取: %v", u)
	}
	if o := tester.OwnedWrites(); len(o) > 0 {
		t.Errorf("存在非法信号写入: %v", o)
	}
}
