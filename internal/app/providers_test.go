package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type modelTransportFunc func(*http.Request) (*http.Response, error)

func (f modelTransportFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func TestOllamaTemperatureIncludesZero(t *testing.T) {
	for _, temperature := range []float64{0, 0.7} {
		t.Run(fmt.Sprintf("%g", temperature), func(t *testing.T) {
			fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body struct {
					Options struct {
						Temperature *float64 `json:"temperature"`
						NumPredict  int      `json:"num_predict"`
					} `json:"options"`
					Messages []any `json:"messages"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if body.Options.Temperature == nil || *body.Options.Temperature != temperature || body.Options.NumPredict != 32 || len(body.Messages) != 1 {
					t.Errorf("Ollama 请求参数异常: %+v", body)
				}
				jsonResponse(w, 200, map[string]any{"model": "answer-model", "message": map[string]string{"role": "assistant", "content": "OK"}, "done": true})
			}))
			defer fake.Close()
			content, _, err := newModelClient().chat(t.Context(), ServiceConfig{Protocol: ProtocolOllamaChat, BaseURL: fake.URL},
				ModelConfig{Model: "answer-model"}, []chatMessage{{Role: "user", Content: "参数测试"}}, temperature, 32)
			if err != nil || content != "OK" {
				t.Fatalf("Ollama 调用失败: %q %v", content, err)
			}
		})
	}
}

func TestGeminiUsesSharedHTTPTimeout(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		jsonResponse(w, 200, map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"role": "model", "parts": []any{map[string]string{"text": "OK"}}}, "finishReason": "STOP"}}})
	}))
	defer fake.Close()
	var called atomic.Bool
	client := newModelClient()
	client.http = &http.Client{Timeout: 20 * time.Millisecond, Transport: modelTransportFunc(func(request *http.Request) (*http.Response, error) {
		called.Store(true)
		<-request.Context().Done()
		return nil, request.Context().Err()
	})}
	_, _, err := client.chat(t.Context(), ServiceConfig{Protocol: ProtocolGeminiGenerate, BaseURL: fake.URL, APIKey: "test-key"},
		ModelConfig{Model: "answer-model"}, []chatMessage{{Role: "user", Content: "超时测试"}}, 0.1, 32)
	if !called.Load() || err == nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Gemini 未使用共享客户端的超时: called=%v error=%v", called.Load(), err)
	}
}

func TestAnthropicMessagesProtocol(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" {
			t.Errorf("路径异常: %s", r.URL.Path)
		}
		if r.Header.Get("x-api-key") != "ant-key" || r.Header.Get("anthropic-version") == "" {
			t.Errorf("请求头缺失: %+v", r.Header)
		}
		var body struct {
			Model    string `json:"model"`
			System   string `json:"system"`
			Messages []struct {
				Role    string           `json:"role"`
				Content []map[string]any `json:"content"`
			} `json:"messages"`
			Tools []map[string]any `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body.System != "系统指令" || len(body.Messages) != 1 || len(body.Tools) != 1 {
			t.Errorf("Anthropic 请求体异常: %+v", body)
		}
		jsonResponse(w, 200, map[string]any{
			"content": []any{
				map[string]any{"type": "thinking", "thinking": "思考过程"},
				map[string]any{"type": "text", "text": "<answer>A</answer>"},
				map[string]any{"type": "tool_use", "id": "tu_1", "name": "lookup_history", "input": map[string]string{"query": "网络"}},
			},
			"usage": map[string]int{"input_tokens": 12, "output_tokens": 8},
		})
	}))
	defer fake.Close()

	resp, err := newModelClient().invoke(
		t.Context(),
		ServiceConfig{Protocol: ProtocolAnthropicMessages, BaseURL: fake.URL, APIKey: "ant-key"},
		ModelConfig{Model: "claude-test"},
		[]chatMessage{
			{Role: "system", Content: "系统指令"},
			{Role: "user", Content: []contentPart{textPart("看图"), imagePart([]byte("\x89PNG\r\n\x1a\n"))}},
		},
		[]toolDefinition{{Name: "lookup_history", Description: "检索", Parameters: map[string]any{"type": "object"}}},
		0.2, 256,
	)
	if err != nil {
		t.Fatalf("Anthropic 调用失败: %v", err)
	}
	if resp.Content != "<answer>A</answer>" || resp.Reasoning != "思考过程" || len(resp.ToolCalls) != 1 || resp.Usage.TotalTokens != 20 {
		t.Fatalf("Anthropic 解析异常: %+v", resp)
	}
}

func TestGeminiGenerateContentProtocol(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/v1beta/models/gemini-2.5-flash:generateContent") {
			t.Errorf("路径异常: %s", r.URL.Path)
		}
		if r.Header.Get("x-goog-api-key") != "gem-key" {
			t.Errorf("缺少密钥头: %+v", r.Header)
		}
		jsonResponse(w, 200, map[string]any{
			"candidates": []any{map[string]any{
				"content": map[string]any{
					"role": "model",
					"parts": []any{
						map[string]any{"text": "先分析", "thought": true},
						map[string]any{"text": "<answer>B</answer>"},
						map[string]any{"functionCall": map[string]any{"name": "lookup_history", "args": map[string]string{"query": "协议"}}},
					},
				},
			}},
			"usageMetadata": map[string]int{"promptTokenCount": 10, "candidatesTokenCount": 6, "totalTokenCount": 16},
		})
	}))
	defer fake.Close()

	resp, err := newModelClient().invoke(
		t.Context(),
		ServiceConfig{Protocol: ProtocolGeminiGenerate, BaseURL: fake.URL, APIKey: "gem-key"},
		ModelConfig{Model: "gemini-2.5-flash"},
		[]chatMessage{{Role: "system", Content: "系统"}, {Role: "user", Content: "题目"}},
		[]toolDefinition{{Name: "lookup_history", Description: "检索", Parameters: map[string]any{"type": "object"}}},
		0.1, 128,
	)
	if err != nil {
		t.Fatalf("Gemini 调用失败: %v", err)
	}
	if resp.Content != "<answer>B</answer>" || resp.Reasoning != "先分析" || len(resp.ToolCalls) != 1 || resp.Usage.TotalTokens != 16 {
		t.Fatalf("Gemini 解析异常: %+v", resp)
	}
}

func TestOpenAIDeepSeekThinkingAndError(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["reasoning_effort"] != "max" || body["temperature"] != nil {
			t.Errorf("DeepSeek 参数异常: %+v", body)
		}
		if _, ok := body["thinking"]; !ok {
			t.Errorf("DeepSeek 缺少 thinking 参数: %+v", body)
		}
		jsonResponse(w, 429, map[string]any{"error": map[string]any{"message": "rate limited"}})
	}))
	defer fake.Close()

	_, _, err := newModelClient().chat(
		t.Context(),
		ServiceConfig{Protocol: ProtocolOpenAIChat, BaseURL: fake.URL, APIKey: "ds-key", Vendor: "deepseek"},
		ModelConfig{Model: "deepseek-reasoner", ReasoningEffort: "max"},
		[]chatMessage{{Role: "user", Content: "测试"}},
		0.5, 0,
	)
	if err == nil || !strings.Contains(err.Error(), "429") || !strings.Contains(err.Error(), "rate limited") {
		t.Fatalf("错误格式异常: %v", err)
	}
}
