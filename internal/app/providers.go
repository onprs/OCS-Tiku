package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

const maxModelResponseBytes = 32 << 20

var statusCodePattern = regexp.MustCompile(`(?i)\b(4[0-9]{2}|5[0-9]{2})\b`)

type httpStatusError struct {
	StatusCode int
	Message    string
}

func (e *httpStatusError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("模型请求失败 (%d): %s", e.StatusCode, e.Message)
	}
	return fmt.Sprintf("模型请求失败 (%d)", e.StatusCode)
}

// validateEndpoint 校验服务地址：必须为 http(s)、无凭据与查询串。
func validateEndpoint(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	target, err := url.Parse(raw)
	if err != nil || (target.Scheme != "https" && target.Scheme != "http") || target.Host == "" ||
		target.User != nil || target.RawQuery != "" || target.Fragment != "" || target.Opaque != "" {
		return errors.New("服务地址无效")
	}
	return nil
}

// callProvider 按服务协议发送 HTTP JSON 请求并解析响应。
func (c *ModelClient) callProvider(ctx context.Context, service ServiceConfig, model ModelConfig, messages []chatMessage, tools []toolDefinition, temperature float64, tokens int) (chatResponse, error) {
	switch service.Protocol {
	case ProtocolOpenAIChat:
		return c.callOpenAI(ctx, service, model, messages, tools, temperature, tokens)
	case ProtocolAnthropicMessages:
		return c.callAnthropic(ctx, service, model, messages, tools, temperature, tokens)
	case ProtocolGeminiGenerate:
		return c.callGemini(ctx, service, model, messages, tools, temperature, tokens)
	case ProtocolOllamaChat:
		return c.callOllama(ctx, service, model, messages, tools, temperature, tokens)
	default:
		return chatResponse{}, fmt.Errorf("未知协议: %s", service.Protocol)
	}
}

func (c *ModelClient) postJSON(ctx context.Context, endpoint string, headers map[string]string, payload any, out any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		if value != "" {
			req.Header.Set(key, value)
		}
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxModelResponseBytes))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &httpStatusError{StatusCode: resp.StatusCode, Message: extractErrorMessage(body)}
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("解析模型响应失败: %w", err)
	}
	return nil
}

func extractErrorMessage(body []byte) string {
	var parsed struct {
		Error   any    `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &parsed); err == nil {
		switch value := parsed.Error.(type) {
		case string:
			if strings.TrimSpace(value) != "" {
				return strings.TrimSpace(value)
			}
		case map[string]any:
			if msg, ok := value["message"].(string); ok && strings.TrimSpace(msg) != "" {
				return strings.TrimSpace(msg)
			}
		}
		if strings.TrimSpace(parsed.Message) != "" {
			return strings.TrimSpace(parsed.Message)
		}
	}
	return truncateText(strings.TrimSpace(string(body)), 400)
}

// messageText 提取消息中的纯文本内容。
func messageText(content any) (string, error) {
	switch value := content.(type) {
	case nil:
		return "", nil
	case string:
		return value, nil
	case []contentPart:
		var parts []string
		for _, part := range value {
			if part.Type == "text" && part.Text != "" {
				parts = append(parts, part.Text)
			}
		}
		return strings.Join(parts, "\n"), nil
	default:
		return "", errors.New("消息格式无效")
	}
}

// splitDataURL 拆分 data URL 为 MIME 类型与 base64 数据。
func splitDataURL(raw string) (string, string, error) {
	rest, ok := strings.CutPrefix(raw, "data:")
	if !ok {
		return "", "", errors.New("图片数据无效")
	}
	mime, data, ok := strings.Cut(rest, ";base64,")
	if !ok {
		return "", "", errors.New("图片数据无效")
	}
	return mime, data, nil
}

func (c *ModelClient) callOpenAI(ctx context.Context, service ServiceConfig, model ModelConfig, messages []chatMessage, tools []toolDefinition, temperature float64, tokens int) (chatResponse, error) {
	base := strings.TrimRight(strings.TrimSpace(service.BaseURL), "/")
	if base == "" {
		base = "https://api.openai.com/v1"
	}
	endpoint := base
	if !strings.HasSuffix(endpoint, "/chat/completions") {
		endpoint += "/chat/completions"
	}

	encoded := make([]map[string]any, 0, len(messages))
	for _, msg := range messages {
		item := map[string]any{"role": msg.Role}
		switch content := msg.Content.(type) {
		case nil:
			if len(msg.ToolCalls) == 0 {
				item["content"] = ""
			}
		case string:
			item["content"] = content
		case []contentPart:
			parts := make([]map[string]any, 0, len(content))
			for _, part := range content {
				switch part.Type {
				case "text":
					parts = append(parts, map[string]any{"type": "text", "text": part.Text})
				case "image_url":
					if part.ImageURL == nil {
						continue
					}
					if _, _, err := splitDataURL(part.ImageURL.URL); err != nil {
						return chatResponse{}, err
					}
					parts = append(parts, map[string]any{
						"type":      "image_url",
						"image_url": map[string]string{"url": part.ImageURL.URL},
					})
				}
			}
			item["content"] = parts
		default:
			return chatResponse{}, errors.New("消息格式无效")
		}
		if len(msg.ToolCalls) > 0 {
			calls := make([]map[string]any, 0, len(msg.ToolCalls))
			for _, call := range msg.ToolCalls {
				calls = append(calls, map[string]any{
					"id":   call.ID,
					"type": "function",
					"function": map[string]string{
						"name":      call.Name,
						"arguments": call.Arguments,
					},
				})
			}
			item["tool_calls"] = calls
			if service.Vendor == "deepseek" && msg.Reasoning != "" {
				item["reasoning_content"] = msg.Reasoning
			}
		}
		if msg.ToolCallID != "" {
			item["tool_call_id"] = msg.ToolCallID
		}
		encoded = append(encoded, item)
	}

	payload := map[string]any{
		"model":    model.Model,
		"messages": encoded,
	}
	if service.Vendor == "deepseek" {
		payload["thinking"] = map[string]string{"type": "enabled"}
		if model.ReasoningEffort != "" {
			payload["reasoning_effort"] = model.ReasoningEffort
		}
	} else {
		payload["temperature"] = temperature
	}
	if tokens > 0 {
		payload["max_tokens"] = tokens
	}
	if len(tools) > 0 {
		toolList := make([]map[string]any, 0, len(tools))
		for _, def := range tools {
			toolList = append(toolList, map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        def.Name,
					"description": def.Description,
					"parameters":  def.Parameters,
				},
			})
		}
		payload["tools"] = toolList
	}

	var rawResp struct {
		Choices []struct {
			Message struct {
				Content          any    `json:"content"`
				ReasoningContent string `json:"reasoning_content"`
				Reasoning        string `json:"reasoning"`
				ToolCalls        []struct {
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			TotalTokens      int `json:"total_tokens"`
		} `json:"usage"`
	}
	headers := map[string]string{"Authorization": "Bearer " + service.APIKey}
	if err := c.postJSON(ctx, endpoint, headers, payload, &rawResp); err != nil {
		return chatResponse{}, err
	}
	if len(rawResp.Choices) == 0 {
		return chatResponse{}, errors.New("模型未返回结果")
	}
	msg := rawResp.Choices[0].Message
	result := chatResponse{
		Content:   extractOpenAIContent(msg.Content),
		Reasoning: msg.ReasoningContent,
		Usage: tokenUsage{
			PromptTokens:     rawResp.Usage.PromptTokens,
			CompletionTokens: rawResp.Usage.CompletionTokens,
			TotalTokens:      rawResp.Usage.TotalTokens,
		},
	}
	if result.Reasoning == "" {
		result.Reasoning = msg.Reasoning
	}
	if result.Usage.TotalTokens == 0 && (result.Usage.PromptTokens > 0 || result.Usage.CompletionTokens > 0) {
		result.Usage.TotalTokens = result.Usage.PromptTokens + result.Usage.CompletionTokens
	}
	for i, call := range msg.ToolCalls {
		id := call.ID
		if id == "" {
			id = fmt.Sprintf("call_%d", i+1)
		}
		result.ToolCalls = append(result.ToolCalls, toolCall{
			ID:        id,
			Name:      call.Function.Name,
			Arguments: call.Function.Arguments,
		})
	}
	return result, nil
}

func extractOpenAIContent(raw any) string {
	switch value := raw.(type) {
	case string:
		return value
	case []any:
		var builder strings.Builder
		for _, item := range value {
			if part, ok := item.(map[string]any); ok {
				if text, ok := part["text"].(string); ok {
					builder.WriteString(text)
				}
			}
		}
		return builder.String()
	default:
		return ""
	}
}

func (c *ModelClient) callAnthropic(ctx context.Context, service ServiceConfig, model ModelConfig, messages []chatMessage, tools []toolDefinition, temperature float64, tokens int) (chatResponse, error) {
	base := strings.TrimRight(strings.TrimSpace(service.BaseURL), "/")
	if base == "" {
		base = "https://api.anthropic.com"
	}
	endpoint := base
	switch {
	case strings.HasSuffix(endpoint, "/v1/messages"):
	case strings.HasSuffix(endpoint, "/v1"):
		endpoint += "/messages"
	default:
		endpoint += "/v1/messages"
	}

	var systemParts []string
	encoded := make([]map[string]any, 0, len(messages))
	for _, msg := range messages {
		if msg.Role == "system" {
			text, err := messageText(msg.Content)
			if err != nil {
				return chatResponse{}, err
			}
			if strings.TrimSpace(text) != "" {
				systemParts = append(systemParts, text)
			}
			continue
		}
		if msg.Role == "tool" {
			text, err := messageText(msg.Content)
			if err != nil {
				return chatResponse{}, err
			}
			block := map[string]any{
				"type":        "tool_result",
				"tool_use_id": msg.ToolCallID,
				"content":     text,
			}
			if len(encoded) > 0 && encoded[len(encoded)-1]["role"] == "user" {
				if blocks, ok := encoded[len(encoded)-1]["content"].([]map[string]any); ok {
					encoded[len(encoded)-1]["content"] = append(blocks, block)
					continue
				}
			}
			encoded = append(encoded, map[string]any{"role": "user", "content": []map[string]any{block}})
			continue
		}
		blocks := make([]map[string]any, 0)
		switch content := msg.Content.(type) {
		case nil:
		case string:
			if content != "" {
				blocks = append(blocks, map[string]any{"type": "text", "text": content})
			}
		case []contentPart:
			for _, part := range content {
				switch part.Type {
				case "text":
					blocks = append(blocks, map[string]any{"type": "text", "text": part.Text})
				case "image_url":
					if part.ImageURL == nil {
						continue
					}
					mime, data, err := splitDataURL(part.ImageURL.URL)
					if err != nil {
						return chatResponse{}, err
					}
					blocks = append(blocks, map[string]any{
						"type": "image",
						"source": map[string]string{
							"type":       "base64",
							"media_type": mime,
							"data":       data,
						},
					})
				}
			}
		default:
			return chatResponse{}, errors.New("消息格式无效")
		}
		for _, call := range msg.ToolCalls {
			input := map[string]any{}
			if strings.TrimSpace(call.Arguments) != "" {
				_ = json.Unmarshal([]byte(call.Arguments), &input)
			}
			blocks = append(blocks, map[string]any{
				"type":  "tool_use",
				"id":    call.ID,
				"name":  call.Name,
				"input": input,
			})
		}
		if len(blocks) == 0 {
			blocks = append(blocks, map[string]any{"type": "text", "text": ""})
		}
		encoded = append(encoded, map[string]any{"role": msg.Role, "content": blocks})
	}

	maxTokens := tokens
	if maxTokens <= 0 {
		maxTokens = 2048
	}
	payload := map[string]any{
		"model":       model.Model,
		"max_tokens":  maxTokens,
		"temperature": temperature,
		"messages":    encoded,
	}
	if len(systemParts) > 0 {
		payload["system"] = strings.Join(systemParts, "\n")
	}
	if len(tools) > 0 {
		toolList := make([]map[string]any, 0, len(tools))
		for _, def := range tools {
			toolList = append(toolList, map[string]any{
				"name":         def.Name,
				"description":  def.Description,
				"input_schema": def.Parameters,
			})
		}
		payload["tools"] = toolList
	}

	var rawResp struct {
		Content []struct {
			Type     string          `json:"type"`
			Text     string          `json:"text"`
			Thinking string          `json:"thinking"`
			ID       string          `json:"id"`
			Name     string          `json:"name"`
			Input    json.RawMessage `json:"input"`
		} `json:"content"`
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	headers := map[string]string{
		"x-api-key":         service.APIKey,
		"anthropic-version": "2023-06-01",
	}
	if err := c.postJSON(ctx, endpoint, headers, payload, &rawResp); err != nil {
		return chatResponse{}, err
	}
	var textBuilder, reasoningBuilder strings.Builder
	var calls []toolCall
	for i, block := range rawResp.Content {
		switch block.Type {
		case "text":
			textBuilder.WriteString(block.Text)
		case "thinking":
			reasoningBuilder.WriteString(block.Thinking)
		case "tool_use":
			id := block.ID
			if id == "" {
				id = fmt.Sprintf("tool_%d", i+1)
			}
			args := "{}"
			if len(block.Input) > 0 {
				args = string(block.Input)
			}
			calls = append(calls, toolCall{ID: id, Name: block.Name, Arguments: args})
		}
	}
	return chatResponse{
		Content:   textBuilder.String(),
		Reasoning: reasoningBuilder.String(),
		ToolCalls: calls,
		Usage: tokenUsage{
			PromptTokens:     rawResp.Usage.InputTokens,
			CompletionTokens: rawResp.Usage.OutputTokens,
			TotalTokens:      rawResp.Usage.InputTokens + rawResp.Usage.OutputTokens,
		},
	}, nil
}

func (c *ModelClient) callGemini(ctx context.Context, service ServiceConfig, model ModelConfig, messages []chatMessage, tools []toolDefinition, temperature float64, tokens int) (chatResponse, error) {
	base := strings.TrimRight(strings.TrimSpace(service.BaseURL), "/")
	if base == "" {
		base = "https://generativelanguage.googleapis.com"
	}
	modelName := strings.TrimPrefix(strings.TrimSpace(model.Model), "models/")
	var endpoint string
	switch {
	case strings.HasSuffix(base, "/v1beta") || strings.HasSuffix(base, "/v1"):
		endpoint = base + "/models/" + url.PathEscape(modelName) + ":generateContent"
	default:
		endpoint = base + "/v1beta/models/" + url.PathEscape(modelName) + ":generateContent"
	}

	var systemParts []map[string]any
	contents := make([]map[string]any, 0, len(messages))
	for _, msg := range messages {
		if msg.Role == "system" {
			text, err := messageText(msg.Content)
			if err != nil {
				return chatResponse{}, err
			}
			if strings.TrimSpace(text) != "" {
				systemParts = append(systemParts, map[string]any{"text": text})
			}
			continue
		}
		if msg.Role == "tool" {
			text, err := messageText(msg.Content)
			if err != nil {
				return chatResponse{}, err
			}
			part := map[string]any{
				"functionResponse": map[string]any{
					"name":     msg.ToolName,
					"response": map[string]any{"result": text},
				},
			}
			if len(contents) > 0 && contents[len(contents)-1]["role"] == "user" {
				if parts, ok := contents[len(contents)-1]["parts"].([]map[string]any); ok {
					contents[len(contents)-1]["parts"] = append(parts, part)
					continue
				}
			}
			contents = append(contents, map[string]any{"role": "user", "parts": []map[string]any{part}})
			continue
		}
		role := "user"
		if msg.Role == "assistant" {
			role = "model"
		}
		parts := make([]map[string]any, 0)
		switch content := msg.Content.(type) {
		case nil:
		case string:
			if content != "" {
				parts = append(parts, map[string]any{"text": content})
			}
		case []contentPart:
			for _, part := range content {
				switch part.Type {
				case "text":
					parts = append(parts, map[string]any{"text": part.Text})
				case "image_url":
					if part.ImageURL == nil {
						continue
					}
					mime, data, err := splitDataURL(part.ImageURL.URL)
					if err != nil {
						return chatResponse{}, err
					}
					parts = append(parts, map[string]any{
						"inlineData": map[string]string{"mimeType": mime, "data": data},
					})
				}
			}
		default:
			return chatResponse{}, errors.New("消息格式无效")
		}
		for _, call := range msg.ToolCalls {
			args := map[string]any{}
			if strings.TrimSpace(call.Arguments) != "" {
				_ = json.Unmarshal([]byte(call.Arguments), &args)
			}
			parts = append(parts, map[string]any{
				"functionCall": map[string]any{
					"name": call.Name,
					"args": args,
				},
			})
		}
		if len(parts) == 0 {
			parts = append(parts, map[string]any{"text": ""})
		}
		contents = append(contents, map[string]any{"role": role, "parts": parts})
	}

	genCfg := map[string]any{"temperature": temperature}
	if tokens > 0 {
		genCfg["maxOutputTokens"] = tokens
	}
	payload := map[string]any{
		"contents":         contents,
		"generationConfig": genCfg,
	}
	if len(systemParts) > 0 {
		payload["systemInstruction"] = map[string]any{"parts": systemParts}
	}
	if len(tools) > 0 {
		decls := make([]map[string]any, 0, len(tools))
		for _, def := range tools {
			decls = append(decls, map[string]any{
				"name":        def.Name,
				"description": def.Description,
				"parameters":  def.Parameters,
			})
		}
		payload["tools"] = []map[string]any{{"functionDeclarations": decls}}
	}

	var rawResp struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text         string `json:"text"`
					Thought      bool   `json:"thought"`
					FunctionCall *struct {
						Name string          `json:"name"`
						Args json.RawMessage `json:"args"`
					} `json:"functionCall"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		UsageMetadata struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
			TotalTokenCount      int `json:"totalTokenCount"`
		} `json:"usageMetadata"`
	}
	headers := map[string]string{"x-goog-api-key": service.APIKey}
	if err := c.postJSON(ctx, endpoint, headers, payload, &rawResp); err != nil {
		return chatResponse{}, err
	}
	if len(rawResp.Candidates) == 0 {
		return chatResponse{}, errors.New("模型未返回结果")
	}
	var textBuilder, reasoningBuilder strings.Builder
	var calls []toolCall
	for i, part := range rawResp.Candidates[0].Content.Parts {
		if part.FunctionCall != nil {
			args := "{}"
			if len(part.FunctionCall.Args) > 0 {
				args = string(part.FunctionCall.Args)
			}
			calls = append(calls, toolCall{
				ID:        fmt.Sprintf("gemini_call_%d", i+1),
				Name:      part.FunctionCall.Name,
				Arguments: args,
			})
			continue
		}
		if part.Thought {
			reasoningBuilder.WriteString(part.Text)
		} else {
			textBuilder.WriteString(part.Text)
		}
	}
	total := rawResp.UsageMetadata.TotalTokenCount
	if total == 0 {
		total = rawResp.UsageMetadata.PromptTokenCount + rawResp.UsageMetadata.CandidatesTokenCount
	}
	return chatResponse{
		Content:   textBuilder.String(),
		Reasoning: reasoningBuilder.String(),
		ToolCalls: calls,
		Usage: tokenUsage{
			PromptTokens:     rawResp.UsageMetadata.PromptTokenCount,
			CompletionTokens: rawResp.UsageMetadata.CandidatesTokenCount,
			TotalTokens:      total,
		},
	}, nil
}

func (c *ModelClient) callOllama(ctx context.Context, service ServiceConfig, model ModelConfig, messages []chatMessage, tools []toolDefinition, temperature float64, tokens int) (chatResponse, error) {
	base := strings.TrimRight(strings.TrimSpace(service.BaseURL), "/")
	if base == "" {
		base = "http://127.0.0.1:11434"
	}
	endpoint := base
	if !strings.HasSuffix(endpoint, "/api/chat") {
		endpoint += "/api/chat"
	}

	encoded := make([]map[string]any, 0, len(messages))
	for _, msg := range messages {
		item := map[string]any{"role": msg.Role}
		switch content := msg.Content.(type) {
		case nil:
			item["content"] = ""
		case string:
			item["content"] = content
		case []contentPart:
			var texts []string
			var images []string
			for _, part := range content {
				switch part.Type {
				case "text":
					texts = append(texts, part.Text)
				case "image_url":
					if part.ImageURL == nil {
						continue
					}
					_, data, err := splitDataURL(part.ImageURL.URL)
					if err != nil {
						return chatResponse{}, err
					}
					images = append(images, data)
				}
			}
			item["content"] = strings.Join(texts, "\n")
			if len(images) > 0 {
				item["images"] = images
			}
		default:
			return chatResponse{}, errors.New("消息格式无效")
		}
		if len(msg.ToolCalls) > 0 {
			calls := make([]map[string]any, 0, len(msg.ToolCalls))
			for _, call := range msg.ToolCalls {
				args := map[string]any{}
				if strings.TrimSpace(call.Arguments) != "" {
					_ = json.Unmarshal([]byte(call.Arguments), &args)
				}
				calls = append(calls, map[string]any{
					"function": map[string]any{"name": call.Name, "arguments": args},
				})
			}
			item["tool_calls"] = calls
		}
		if msg.ToolName != "" {
			item["tool_name"] = msg.ToolName
		}
		encoded = append(encoded, item)
	}

	options := map[string]any{"temperature": temperature}
	if tokens > 0 {
		options["num_predict"] = tokens
	}
	payload := map[string]any{
		"model":    model.Model,
		"messages": encoded,
		"stream":   false,
		"options":  options,
	}
	if len(tools) > 0 {
		toolList := make([]map[string]any, 0, len(tools))
		for _, def := range tools {
			toolList = append(toolList, map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        def.Name,
					"description": def.Description,
					"parameters":  def.Parameters,
				},
			})
		}
		payload["tools"] = toolList
	}

	var rawResp struct {
		Message struct {
			Content   string `json:"content"`
			Thinking  string `json:"thinking"`
			ToolCalls []struct {
				Function struct {
					Name      string          `json:"name"`
					Arguments json.RawMessage `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"message"`
		PromptEvalCount int `json:"prompt_eval_count"`
		EvalCount       int `json:"eval_count"`
	}
	headers := map[string]string{}
	if service.APIKey != "" {
		headers["Authorization"] = "Bearer " + service.APIKey
	}
	if err := c.postJSON(ctx, endpoint, headers, payload, &rawResp); err != nil {
		return chatResponse{}, err
	}
	var calls []toolCall
	for i, call := range rawResp.Message.ToolCalls {
		args := "{}"
		if len(call.Function.Arguments) > 0 {
			var asString string
			if err := json.Unmarshal(call.Function.Arguments, &asString); err == nil {
				args = asString
			} else {
				args = string(call.Function.Arguments)
			}
		}
		calls = append(calls, toolCall{
			ID:        fmt.Sprintf("ollama_call_%d", i+1),
			Name:      call.Function.Name,
			Arguments: args,
		})
	}
	return chatResponse{
		Content:   rawResp.Message.Content,
		Reasoning: rawResp.Message.Thinking,
		ToolCalls: calls,
		Usage: tokenUsage{
			PromptTokens:     rawResp.PromptEvalCount,
			CompletionTokens: rawResp.EvalCount,
			TotalTokens:      rawResp.PromptEvalCount + rawResp.EvalCount,
		},
	}, nil
}

// modelError 把各协议的错误整理为统一文案。
func modelError(err error) error {
	if err == nil {
		return nil
	}
	var statusErr *httpStatusError
	if errors.As(err, &statusErr) {
		return statusErr
	}
	if strings.HasPrefix(err.Error(), "模型请求失败") {
		return err
	}
	if match := statusCodePattern.FindString(err.Error()); match != "" {
		return fmt.Errorf("模型请求失败 (%s): %s", match, err.Error())
	}
	return fmt.Errorf("模型请求失败: %w", err)
}
