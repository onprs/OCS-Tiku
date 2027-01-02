package uiapp_test

import (
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/onprs/OCS-Tiku/internal/uiapp"
)

type recordedReq struct {
	Method string
	Path   string
	Body   map[string]any
}

type mockEnv struct {
	mu             sync.Mutex
	requests       []recordedReq
	info           uiapp.AppInfo
	settings       uiapp.SettingsData
	completed      atomic.Bool
	detailRequests atomic.Int32
	server         *httptest.Server
}

func newMockEnv(t *testing.T) *mockEnv {
	t.Helper()
	capZero := uiapp.Capability{}
	env := &mockEnv{
		info: uiapp.AppInfo{
			Version:          "v0.3.0",
			Address:          "127.0.0.1:8000",
			Host:             "127.0.0.1",
			Port:             8000,
			AnswerModel:      "DeepSeek (saved-model)",
			AnswerConfigured: true,
		},
		settings: uiapp.SettingsData{
			Services: map[string]uiapp.ServiceConfig{
				"deepseek": {
					Name:     "DeepSeek",
					Protocol: "openai-chat",
					BaseURL:  "https://api.deepseek.com",
					APIKey:   "existing-test-key",
					Vendor:   "deepseek",
				},
			},
			Templates: []uiapp.ServiceTemplate{
				{ID: "deepseek", Name: "DeepSeek", Protocol: "openai-chat", BaseURL: "https://api.deepseek.com", Vendor: "deepseek"},
				{ID: "alibaba-cn", Name: "通义千问", Protocol: "openai-chat", BaseURL: "https://dashscope.aliyuncs.com/compatible-mode/v1", Vendor: "alibaba-cn"},
			},
			Protocols: []uiapp.ProtocolInfo{
				{ID: "openai-chat", Label: "OpenAI 兼容"},
			},
			Answer: uiapp.AnswerConfig{
				Temperature: 0.1,
				MaxRetries:  2,
				Answer:      uiapp.ModelConfig{Service: "deepseek", Model: "saved-model", Vision: "off", ToolCall: "off", ReasoningEffort: "max"},
				Caption:     uiapp.ModelConfig{Vision: "auto", ToolCall: "auto"},
				Agent:       uiapp.AgentConfig{Enabled: false, MaxIterations: 3},
			},
			Capability: map[string]uiapp.Capability{"answer": capZero, "caption": capZero},
			Catalog:    uiapp.CatalogStatus{Origin: "builtin", Vendors: 2, Entries: 2},
		},
	}

	retried := uiapp.RecordDetail{
		RecordSummary: uiapp.RecordSummary{
			ID:             2,
			Timestamp:      "2026-01-01T12:01:00",
			Type:           "judgement",
			Status:         "complete",
			ProcessedTitle: "TCP 是面向连接的协议",
			Answer:         "对",
			TotalTimeMS:    280,
			RetryCount:     1,
		},
		RawOptions:       "对\n错",
		ProcessedOptions: "对\n错",
		RawContent:       "<answer>对</answer>",
		AnswerModel:      "saved-model",
		Attempts: []uiapp.AttemptRecord{
			{Attempt: 1, Stage: "answer", Model: "saved-model", Status: "invalid", RawContent: "<answer>A</answer>", Error: "判断题答案必须为“对”或“错”，不能输出选项字母“A”", LatencyMS: 120},
			{Attempt: 2, Stage: "retry", Model: "saved-model", Status: "ok", Answer: "对", RawContent: "<answer>对</answer>", LatencyMS: 160},
		},
		Calls: []uiapp.ModelCall{
			{ID: 1, Slot: "answer", Model: "saved-model", Protocol: "openai-chat", PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15, LatencyMS: 120, Status: "ok"},
			{ID: 2, Slot: "retry", Model: "saved-model", Protocol: "openai-chat", PromptTokens: 18, CompletionTokens: 4, TotalTokens: 22, LatencyMS: 160, Status: "ok"},
		},
	}

	pendingOrDone := func() uiapp.RecordDetail {
		status := "pending"
		answer := ""
		if env.completed.Load() {
			status = "complete"
			answer = "已完成答案"
		}
		return uiapp.RecordDetail{
			RecordSummary: uiapp.RecordSummary{
				ID:             1,
				Timestamp:      "2026-01-01T12:00:00",
				Type:           "single",
				Status:         status,
				ProcessedTitle: "等待处理的题目",
				Answer:         answer,
				TotalTimeMS:    100,
			},
			AnswerModel: "saved-model",
		}
	}

	writeJSON := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}

	env.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var bodyMap map[string]any
		if r.Body != nil && r.ContentLength != 0 {
			_ = json.NewDecoder(r.Body).Decode(&bodyMap)
		}
		env.mu.Lock()
		env.requests = append(env.requests, recordedReq{Method: r.Method, Path: r.URL.Path, Body: bodyMap})
		env.mu.Unlock()

		switch {
		case r.URL.Path == "/api/info":
			env.mu.Lock()
			infoSnap := env.info
			env.mu.Unlock()
			writeJSON(w, 200, infoSnap)
		case r.URL.Path == "/api/dashboard":
			writeJSON(w, 200, uiapp.DashboardData{
				Stats: uiapp.Stats{Today: 7, Total: 12, SuccessRate: 92, AvgTimeMS: 1250, TodayTokens: 123, TotalTokens: 456},
				DailyCounts: []uiapp.DailyCount{
					{Date: "2026-12-28", Count: 5},
					{Date: "2026-12-29", Count: 7},
				},
			})
		case r.URL.Path == "/api/config":
			writeJSON(w, 200, []map[string]any{{"name": "OCS超星LLM题库", "method": "post", "url": "http://127.0.0.1:8000/api/search"}})
		case r.URL.Path == "/api/search" && r.Method == http.MethodPost:
			title, _ := bodyMap["title"].(string)
			writeJSON(w, 200, uiapp.SearchResponse{Question: title, Answer: "A"})
		case r.URL.Path == "/api/settings":
			env.mu.Lock()
			snap := env.settings
			env.mu.Unlock()
			writeJSON(w, 200, snap)
		case r.URL.Path == "/api/settings/server" && r.Method == http.MethodPut:
			host, _ := bodyMap["host"].(string)
			port, _ := bodyMap["port"].(float64)
			env.mu.Lock()
			env.info.Host = host
			env.info.Port = int(port)
			env.mu.Unlock()
			writeJSON(w, 200, map[string]bool{"ok": true})
		case r.URL.Path == "/api/settings/answer" && r.Method == http.MethodPut:
			raw, _ := json.Marshal(bodyMap)
			var ans uiapp.AnswerConfig
			_ = json.Unmarshal(raw, &ans)
			env.mu.Lock()
			env.settings.Answer = ans
			env.mu.Unlock()
			writeJSON(w, 200, map[string]bool{"ok": true})
		case strings.HasPrefix(r.URL.Path, "/api/services/") && r.Method == http.MethodPost:
			id := strings.TrimPrefix(r.URL.Path, "/api/services/")
			env.mu.Lock()
			if _, exists := env.settings.Services[id]; exists {
				env.mu.Unlock()
				writeJSON(w, 409, map[string]string{"error": "服务标识已存在"})
				return
			}
			raw, _ := json.Marshal(bodyMap)
			var svc uiapp.ServiceConfig
			_ = json.Unmarshal(raw, &svc)
			env.settings.Services[id] = svc
			env.mu.Unlock()
			writeJSON(w, 201, map[string]bool{"ok": true})
		case strings.HasPrefix(r.URL.Path, "/api/services/") && r.Method == http.MethodDelete:
			id := strings.TrimPrefix(r.URL.Path, "/api/services/")
			env.mu.Lock()
			delete(env.settings.Services, id)
			env.mu.Unlock()
			writeJSON(w, 200, map[string]bool{"ok": true})
		case r.URL.Path == "/api/models/list":
			writeJSON(w, 200, uiapp.ModelListResponse{Vendor: r.URL.Query().Get("vendor"), Models: []uiapp.ModelEntry{}})
		case strings.HasPrefix(r.URL.Path, "/api/test/"):
			writeJSON(w, 200, map[string]bool{"ok": true})
		case r.URL.Path == "/api/records":
			p := pendingOrDone()
			all := []uiapp.RecordSummary{p.RecordSummary, retried.RecordSummary}
			q := strings.TrimSpace(r.URL.Query().Get("q"))
			st := r.URL.Query().Get("status")
			filtered := make([]uiapp.RecordSummary, 0, len(all))
			for _, rec := range all {
				if q != "" && !strings.Contains(rec.ProcessedTitle, q) && !strings.Contains(rec.Answer, q) {
					continue
				}
				if st == "retried" && rec.RetryCount == 0 {
					continue
				}
				if st == "ok" && (rec.Status != "complete" || rec.Answer == "") {
					continue
				}
				filtered = append(filtered, rec)
			}
			writeJSON(w, 200, uiapp.RecordsResponse{
				Records: filtered,
				Total:   len(filtered),
				Page:    1,
				Pages:   1,
			})
		case r.URL.Path == "/api/records/1":
			env.detailRequests.Add(1)
			writeJSON(w, 200, pendingOrDone())
		case r.URL.Path == "/api/records/2":
			writeJSON(w, 200, retried)
		default:
			writeJSON(w, 404, map[string]string{"error": "not found"})
		}
	}))
	t.Cleanup(env.server.Close)
	return env
}

func waitForText(t *testing.T, tester *ui.Tester, needle string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tester.Advance(10 * time.Millisecond)
		for _, text := range tester.Texts() {
			if strings.Contains(text, needle) {
				return
			}
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("等待文本 %q 超时，当前页面文本: %v", needle, tester.Texts())
}

func TestDashboardRecordsAndSettingsFlow(t *testing.T) {
	env := newMockEnv(t)
	application := uiapp.New(uiapp.Options{
		Client:         uiapp.NewHTTPClient(env.server.URL),
		InitialPath:    "/",
		DisablePolling: true,
	})
	tester := ui.NewTester(application.View(), 1200, 820)
	defer tester.Close()

	// 1. 数据看板统计、运行状态、OCS 配置展开与一键复制
	waitForText(t, tester, "累计 456 tokens")
	waitForText(t, tester, "平均耗时 1250 ms")
	waitForText(t, tester, "v0.3.0")
	if err := tester.Click("展开配置"); err != nil {
		t.Fatalf("点击展开配置失败: %v", err)
	}
	waitForText(t, tester, "OCS超星LLM题库")
	if err := tester.Click("一键复制"); err != nil {
		t.Fatalf("点击一键复制失败: %v", err)
	}
	tester.Advance(20 * time.Millisecond)
	if !strings.Contains(tester.Clipboard(), "/api/search") {
		t.Fatalf("剪贴板未写入 OCS 题库配置: %q", tester.Clipboard())
	}

	// 1.5 模拟测试答题弹窗全流程
	if err := tester.Click("测试答题"); err != nil {
		t.Fatalf("点击测试答题失败: %v", err)
	}
	waitForText(t, tester, "示例单选题")
	if err := tester.Click("示例单选题"); err != nil {
		t.Fatalf("点击示例单选题失败: %v", err)
	}
	if err := tester.Click("开始测试"); err != nil {
		t.Fatalf("点击开始测试失败: %v", err)
	}
	waitForText(t, tester, "返回答案")
	if err := tester.Click("关闭"); err != nil {
		t.Fatalf("关闭测试弹窗失败: %v", err)
	}

	// 2. 切换到系统设置 -> 模型服务
	if err := tester.Click("系统设置"); err != nil {
		t.Fatalf("点击系统设置失败: %v", err)
	}
	waitForText(t, tester, "已配置的服务")
	if err := tester.Click("通义千问"); err != nil {
		t.Fatalf("点击通义千问模板失败: %v", err)
	}
	waitForText(t, tester, "服务标识")
	if err := tester.Click("保存"); err != nil {
		t.Fatalf("点击保存服务失败: %v", err)
	}
	waitForText(t, tester, "自定义服务")
	waitForText(t, tester, "alibaba-cn")

	// 再次点击 DeepSeek 模板按钮，应自动生成不冲突标识 deepseek-2 并保存不覆盖已有服务
	env.mu.Lock()
	if _, ok := env.settings.Services["alibaba-cn"]; !ok {
		env.mu.Unlock()
		t.Fatal("通义千问服务未写入后端")
	}
	env.mu.Unlock()
	if info, ok := tester.AccessByRole(ui.RoleButton, "DeepSeek"); ok {
		tester.ClickAt(ui.Point{X: info.Bounds.X + info.Bounds.W/2, Y: info.Bounds.Y + info.Bounds.H/2})
	} else {
		t.Fatal("未找到 DeepSeek 模板按钮")
	}
	waitForText(t, tester, "deepseek-2")
	if err := tester.Click("保存"); err != nil {
		t.Fatalf("点击保存第二个 DeepSeek 失败: %v", err)
	}
	waitForText(t, tester, "自定义服务")
	env.mu.Lock()
	if env.settings.Services["deepseek"].APIKey != "existing-test-key" {
		env.mu.Unlock()
		t.Fatal("新增同厂商服务覆盖了已有服务密钥")
	}
	if _, ok := env.settings.Services["deepseek-2"]; !ok {
		env.mu.Unlock()
		t.Fatal("未生成并保存 deepseek-2")
	}
	env.mu.Unlock()

	// 3. 答题模型 Tab -> 连通性测试提交未保存草稿
	if err := tester.Click("答题模型"); err != nil {
		t.Fatalf("切换答题模型 Tab 失败: %v", err)
	}
	waitForText(t, tester, "回答模型")
	if err := tester.Click("测试连通性"); err != nil {
		t.Fatalf("点击测试连通性失败: %v", err)
	}
	waitForText(t, tester, "连通性测试通过")
	env.mu.Lock()
	foundTestReq := slices.ContainsFunc(env.requests, func(r recordedReq) bool {
		return r.Method == http.MethodPost && r.Path == "/api/test/answer"
	})
	env.mu.Unlock()
	if !foundTestReq {
		t.Fatal("未发送 POST /api/test/answer 连通性请求")
	}

	// 4. 答题设置 Tab -> 不暴露内部提示词并保存
	if err := tester.Click("答题设置"); err != nil {
		t.Fatalf("切换答题设置 Tab 失败: %v", err)
	}
	waitForText(t, tester, "异常重试次数")
	allTexts := strings.Join(tester.Texts(), "\n")
	if strings.Contains(allTexts, "答题提示词") || strings.Contains(allTexts, "图片转述提示词") {
		t.Fatal("答题设置不应暴露内部提示词")
	}
	if err := tester.Click("保存配置"); err != nil {
		t.Fatalf("点击保存配置失败: %v", err)
	}
	waitForText(t, tester, "答题设置已更新")

	// 4.5 服务设置 Tab -> 保存监听设置
	if err := tester.Click("服务设置"); err != nil {
		t.Fatalf("切换服务设置 Tab 失败: %v", err)
	}
	waitForText(t, tester, "当前监听地址")
	if err := tester.Click("保存服务设置"); err != nil {
		t.Fatalf("点击保存服务设置失败: %v", err)
	}
	waitForText(t, tester, "重启应用后生效")

	// 5. 题库记录 -> 本地时间戳不偏移 + 状态筛选 + 待处理详情自动轮询并停止
	if err := tester.Click("题库记录"); err != nil {
		t.Fatalf("切换题库记录失败: %v", err)
	}
	waitForText(t, tester, "等待处理的题目")
	waitForText(t, tester, "2026-01-01 12:00:00")

	if err := tester.Click("有重试"); err != nil {
		t.Fatalf("点击有重试筛选失败: %v", err)
	}
	waitForText(t, tester, "共 1 条记录")
	if err := tester.Click("全部"); err != nil {
		t.Fatalf("切换回全部失败: %v", err)
	}
	waitForText(t, tester, "等待处理的题目")

	if err := tester.Click("等待处理的题目"); err != nil {
		t.Fatalf("点击待处理记录失败: %v", err)
	}
	waitForText(t, tester, "处理中...")
	env.completed.Store(true)
	tester.Advance(1100 * time.Millisecond)
	waitForText(t, tester, "已完成答案")
	afterDone := env.detailRequests.Load()
	tester.Advance(2500 * time.Millisecond)
	time.Sleep(30 * time.Millisecond)
	tester.Advance(10 * time.Millisecond)
	if env.detailRequests.Load() != afterDone {
		t.Fatalf("记录完成后仍继续轮询: before=%d after=%d", afterDone, env.detailRequests.Load())
	}

	// 6. 重试记录详情展示与窄屏卡片布局适配
	if err := tester.Click("关闭"); err != nil {
		t.Fatalf("关闭详情弹窗失败: %v", err)
	}
	tester.Advance(20 * time.Millisecond)
	if err := tester.Click("TCP 是面向连接的协议"); err != nil {
		t.Fatalf("点击重试记录失败: %v", err)
	}
	waitForText(t, tester, "作答与重试记录")
	waitForText(t, tester, "采纳答案：对")
	tester.Resize(375, 812)
	tester.Advance(20 * time.Millisecond)
	if err := tester.Click("关闭"); err != nil {
		t.Fatalf("窄屏下关闭弹窗失败: %v", err)
	}
	waitForText(t, tester, "#2")

	// 校验响应式编程规范零违规
	if u := tester.Untracked(); len(u) > 0 {
		t.Errorf("存在未追踪的信号读取: %v", u)
	}
	if o := tester.OwnedWrites(); len(o) > 0 {
		t.Errorf("存在非法的信号写入: %v", o)
	}
}

func TestWebResponsiveCenteringAndBreakpoints(t *testing.T) {
	env := newMockEnv(t)
	application := uiapp.New(uiapp.Options{
		Client:         uiapp.NewHTTPClient(env.server.URL),
		InitialPath:    "/",
		DisablePolling: true,
	})
	tester := ui.NewTester(application.View(), 1920, 950)
	defer tester.Close()

	waitForText(t, tester, "累计 456 tokens")
	tester.Advance(400 * time.Millisecond)
	tester.Frame()

	// 1. 1920px 宽屏下，右侧主区域（1920-226=1694px）内的 MaxWidth(1180) 内容应水平居中，
	// 而不是贴左留下右侧大片空白：右边缘“刷新”按钮的右侧留白应明显大于默认 28px，与左侧对称。
	refreshBtn, ok := tester.AccessByRole(ui.RoleButton, "刷新")
	if !ok {
		t.Fatal("未找到刷新按钮")
	}
	rightGap := 1920 - (refreshBtn.Bounds.X + refreshBtn.Bounds.W)
	if rightGap < 200 || rightGap > 360 {
		t.Fatalf("1920px 宽屏下内容区未在右侧主画布水平居中: 刷新按钮 bounds=%+v, rightGap=%.1f", refreshBtn.Bounds, rightGap)
	}

	// 1.5 1920px 宽屏下，三个一级页面的左边缘应完全对齐（统一 MaxWidth 1180），切页不发生水平跳动。
	dashSub, ok := tester.Find("OCS 题库的运行概览与大模型解析数据统计。")
	if !ok {
		t.Fatal("未找到数据看板副标题")
	}
	if err := tester.Click("系统设置"); err != nil {
		t.Fatalf("切换系统设置失败: %v", err)
	}
	waitForText(t, tester, "管理模型服务、选择答题模型并调整答题与监听参数。")
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	settingsSub, ok := tester.Find("管理模型服务、选择答题模型并调整答题与监听参数。")
	if !ok {
		t.Fatal("未找到系统设置副标题")
	}
	if diff := dashSub.X - settingsSub.X; diff < -1 || diff > 1 {
		t.Fatalf("宽屏切页左边缘不一致: dashboard.X=%.1f, settings.X=%.1f", dashSub.X, settingsSub.X)
	}

	// 2. 分屏 900x720（含 226px 侧边栏，实际内容区 674px < 720px）下，题库记录应自动切换卡片视图避免表格挤压。
	if err := tester.Click("题库记录"); err != nil {
		t.Fatalf("切换题库记录失败: %v", err)
	}
	waitForText(t, tester, "TCP 是面向连接的协议")
	tester.Resize(900, 720)
	tester.Advance(100 * time.Millisecond)
	waitForText(t, tester, "#2")

	// 3. 切回 1280x800（内容区 1054px >= 720px）后恢复表格视图。
	tester.Resize(1280, 800)
	tester.Advance(100 * time.Millisecond)
	waitForText(t, tester, "请求时间")

	if u := tester.Untracked(); len(u) > 0 {
		t.Errorf("存在未追踪的信号读取: %v", u)
	}
	if o := tester.OwnedWrites(); len(o) > 0 {
		t.Errorf("存在非法的信号写入: %v", o)
	}
}

func TestWebLayoutOverflowAndMobileTopNav(t *testing.T) {
	longAnswer := "爱国#敬业#诚信#友善（用于校验表格列与窄屏卡片不溢出的超长多空解析答案文本）"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/info":
			_ = json.NewEncoder(w).Encode(uiapp.AppInfo{
				Version: "v0.3.0", Address: "127.0.0.1:8000", Host: "127.0.0.1", Port: 8000, AnswerConfigured: true,
			})
		case "/api/dashboard":
			_ = json.NewEncoder(w).Encode(uiapp.DashboardData{})
		case "/api/config":
			_ = json.NewEncoder(w).Encode([]map[string]any{{"name": "OCS"}})
		case "/api/records":
			_ = json.NewEncoder(w).Encode(uiapp.RecordsResponse{
				Records: []uiapp.RecordSummary{{
					ID:             15,
					Timestamp:      "2027-01-02T09:15:00",
					Type:           "completion",
					Status:         "complete",
					ProcessedTitle: "社会主义核心价值观在公民个人层面的价值准则是哪些？",
					Answer:         longAnswer,
					RetryCount:     2,
				}},
				Total: 1, Page: 1, Pages: 1,
			})
		case "/api/settings":
			_ = json.NewEncoder(w).Encode(uiapp.SettingsData{
				Services: map[string]uiapp.ServiceConfig{
					"siliconflow": {
						Name:     "SiliconFlow（国际）",
						Protocol: "openai-chat",
						BaseURL:  "https://api.siliconflow.com/v1/chat/completions",
					},
				},
				Protocols: []uiapp.ProtocolInfo{{ID: "openai-chat", Label: "OpenAI 兼容"}},
			})
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()

	application := uiapp.New(uiapp.Options{
		Client:         uiapp.NewHTTPClient(srv.URL),
		InitialPath:    "/records",
		DisablePolling: true,
	})
	tester := ui.NewTester(application.View(), 768, 900)
	defer tester.Close()

	waitForText(t, tester, "2027-01-02 09:15:00")
	tester.Advance(200 * time.Millisecond)
	tester.Frame()

	// 1. 768px 平板竖屏下：顶部导航应保持单行，且记录表格中超长答案与重试徽章不得覆盖右侧请求时间列。
	brand768, ok := tester.Find("OCS 题库")
	if !ok {
		t.Fatal("768px 下未找到品牌标题")
	}
	theme768, ok := tester.AccessByRole(ui.RoleButton, "自动")
	if !ok {
		t.Fatal("768px 下未找到外观切换按钮")
	}
	navRec768, ok := tester.AccessByRole(ui.RoleButton, "题库记录")
	if !ok {
		t.Fatal("768px 下未找到题库记录导航按钮")
	}
	if diff := brand768.Y - navRec768.Bounds.Y; diff < -12 || diff > 12 {
		t.Fatalf("768px 下顶部导航应为单行: brand=%+v, nav=%+v", brand768, navRec768.Bounds)
	}
	if diff := theme768.Bounds.Y - navRec768.Bounds.Y; diff < -12 || diff > 12 {
		t.Fatalf("768px 下外观按钮应与导航同行: theme=%+v, nav=%+v", theme768.Bounds, navRec768.Bounds)
	}

	ansRect, ok := tester.Find(longAnswer)
	if !ok {
		t.Fatal("768px 下未找到长答案徽章")
	}
	retryRect, ok := tester.Find("重试 2 次")
	if !ok {
		t.Fatal("768px 下未找到重试徽章")
	}
	timeRect, ok := tester.Find("2027-01-02 09:15:00")
	if !ok {
		t.Fatal("768px 下未找到请求时间")
	}
	if ansRect.X+ansRect.W > retryRect.X {
		t.Fatalf("768px 表格长答案覆盖了重试徽章: ans=%+v, retry=%+v", ansRect, retryRect)
	}
	if retryRect.X+retryRect.W > timeRect.X {
		t.Fatalf("768px 表格解析结果列侵入了请求时间列: retry=%+v, time=%+v", retryRect, timeRect)
	}

	// 2. 360x800 手机窄屏下：顶部导航应为紧凑两行（绝不掉出第 3 行），且卡片内长答案不超出卡片右内边距。
	tester.Resize(360, 800)
	tester.Advance(150 * time.Millisecond)
	tester.Frame()

	brand360, _ := tester.Find("OCS 题库")
	theme360, _ := tester.AccessByRole(ui.RoleButton, "自动")
	navDash360, _ := tester.AccessByRole(ui.RoleButton, "数据看板")
	navSet360, _ := tester.AccessByRole(ui.RoleButton, "系统设置")
	if diff := brand360.Y - theme360.Bounds.Y; diff < -12 || diff > 12 {
		t.Fatalf("360px 下品牌标题与外观按钮应同处第 1 行: brand=%+v, theme=%+v", brand360, theme360.Bounds)
	}
	if diff := navDash360.Bounds.Y - navSet360.Bounds.Y; diff < -4 || diff > 4 {
		t.Fatalf("360px 下三个导航按钮应同处第 2 行: dash=%+v, settings=%+v", navDash360.Bounds, navSet360.Bounds)
	}
	if navDash360.Bounds.Y <= brand360.Y {
		t.Fatalf("360px 下导航行应位于品牌行下方: brand=%+v, dash=%+v", brand360, navDash360.Bounds)
	}

	ansMobile, ok := tester.Find(longAnswer)
	if !ok {
		t.Fatal("360px 下未找到长答案徽章")
	}
	if ansMobile.X+ansMobile.W > 360-16 {
		t.Fatalf("360px 窄屏卡片长答案溢出页面右内边距: ans=%+v", ansMobile)
	}

	// 3. 360px 窄屏下打开测试答题弹窗，副标题不得与右侧“关闭”按钮重叠。
	if err := tester.Click("测试答题"); err != nil {
		t.Fatalf("点击测试答题失败: %v", err)
	}
	waitForText(t, tester, "直接向本地题库接口发起一次完整答题请求并写入记录。")
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	dlgSub, ok := tester.Find("直接向本地题库接口发起一次完整答题请求并写入记录。")
	if !ok {
		t.Fatal("未找到测试答题弹窗副标题")
	}
	closeBtn, ok := tester.AccessByRole(ui.RoleButton, "关闭")
	if !ok {
		t.Fatal("未找到测试答题弹窗关闭按钮")
	}
	if dlgSub.X+dlgSub.W > closeBtn.Bounds.X {
		t.Fatalf("360px 弹窗副标题与关闭按钮发生水平重叠: sub=%+v, close=%+v", dlgSub, closeBtn.Bounds)
	}
	if err := tester.Click("关闭"); err != nil {
		t.Fatalf("关闭测试答题弹窗失败: %v", err)
	}

	// 4. 360px 窄屏下进入系统设置，服务名称不应被右侧操作按钮挤压成多行窄条。
	if err := tester.Click("系统设置"); err != nil {
		t.Fatalf("切换系统设置失败: %v", err)
	}
	waitForText(t, tester, "SiliconFlow（国际）")
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	svcTitle, ok := tester.Find("SiliconFlow（国际）")
	if !ok {
		t.Fatal("未找到服务名称")
	}
	editBtn, ok := tester.AccessByRole(ui.RoleButton, "编辑")
	if !ok {
		t.Fatal("未找到编辑按钮")
	}
	if svcTitle.H > 28 {
		t.Fatalf("360px 下服务名称被挤压折行: bounds=%+v", svcTitle)
	}
	if editBtn.Bounds.Y < svcTitle.Y+svcTitle.H {
		t.Fatalf("360px 下编辑按钮未自动换到服务信息下方: title=%+v, edit=%+v", svcTitle, editBtn.Bounds)
	}

	if u := tester.Untracked(); len(u) > 0 {
		t.Errorf("存在未追踪的信号读取: %v", u)
	}
	if o := tester.OwnedWrites(); len(o) > 0 {
		t.Errorf("存在非法的信号写入: %v", o)
	}
}

func saveSnapshot(t *testing.T, dir, name string, tester *ui.Tester) {
	t.Helper()
	// 推进足够时长让 140ms 淡入及弹簧动画落定后再截屏
	tester.Advance(400 * time.Millisecond)
	tester.Frame()
	img := tester.Image()
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// TestRenderVisualSnapshots 在设置 OCS_PREVIEW_DIR 时导出全页面渲染截图供视觉巡检。
func TestRenderVisualSnapshots(t *testing.T) {
	dir := os.Getenv("OCS_PREVIEW_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	env := newMockEnv(t)
	env.info.AnswerConfigured = false
	application := uiapp.New(uiapp.Options{
		Client:         uiapp.NewHTTPClient(env.server.URL),
		InitialPath:    "/",
		DisablePolling: true,
	})
	tester := ui.NewTester(application.View(), 1140, 760)
	defer tester.Close()
	tester.SetTitleBar(ui.TitleBar{Height: 38, Right: 108})

	waitForText(t, tester, "尚未完成模型配置")
	saveSnapshot(t, dir, "01_dashboard_light", tester)
	_ = tester.Click("深色")
	saveSnapshot(t, dir, "02_dashboard_dark_unconfigured", tester)
	_ = tester.Click("展开配置")
	saveSnapshot(t, dir, "03_dashboard_dark_expanded", tester)
	_ = tester.Click("收起配置")

	_ = tester.Click("题库记录")
	waitForText(t, tester, "TCP 是面向连接的协议")
	saveSnapshot(t, dir, "04_records_dark", tester)

	_ = tester.Click("TCP 是面向连接的协议")
	waitForText(t, tester, "作答与重试记录")
	saveSnapshot(t, dir, "05_records_detail_dark", tester)
	_ = tester.Click("关闭")

	_ = tester.Click("浅色")
	_ = tester.Click("系统设置")
	waitForText(t, tester, "已配置的服务")
	saveSnapshot(t, dir, "06_settings_light", tester)
}
