package app

import (
	"context"
	"errors"
	"strings"
)

var errExceedMaxIterations = errors.New("推理步数超出上限")

type agentTool interface {
	definition() toolDefinition
	InvokableRun(ctx context.Context, arguments string) (string, error)
}

// runAgent 让模型分步推理并调用工具完成作答，返回最终输出文本与思考内容。
// messages 中的用户消息与按题型构造的系统提示词均由调用方提供。
func (s *Solver) runAgent(ctx context.Context, cfg fileConfig, service ServiceConfig, systemPrompt string, messages []chatMessage) (string, string, error) {
	toolMap := map[string]agentTool{}
	var toolDefs []toolDefinition
	if s.store != nil {
		history := &historyTool{store: s.store}
		def := history.definition()
		toolMap[def.Name] = history
		toolDefs = append(toolDefs, def)
	}

	conversation := make([]chatMessage, 0, len(messages)+1)
	if strings.TrimSpace(systemPrompt) != "" {
		conversation = append(conversation, chatMessage{Role: "system", Content: systemPrompt})
	}
	conversation = append(conversation, messages...)

	maxSteps := cfg.Answer.Agent.MaxIterations
	if maxSteps < 1 {
		maxSteps = 1
	}
	for range maxSteps {
		resp, err := s.models.invoke(ctx, service, cfg.Answer.Answer, conversation, toolDefs, cfg.Answer.Temperature, 0)
		if err != nil {
			return "", "", err
		}
		if len(resp.ToolCalls) == 0 {
			if strings.TrimSpace(resp.Content) == "" && strings.TrimSpace(resp.Reasoning) == "" {
				return "", "", errors.New("模型未返回结果")
			}
			return resp.Content, resp.Reasoning, nil
		}
		conversation = append(conversation, chatMessage{
			Role:      "assistant",
			Content:   resp.Content,
			Reasoning: resp.Reasoning,
			ToolCalls: resp.ToolCalls,
		})
		for _, call := range resp.ToolCalls {
			tool, ok := toolMap[call.Name]
			if !ok {
				conversation = append(conversation, chatMessage{
					Role:       "tool",
					ToolCallID: call.ID,
					ToolName:   call.Name,
					Content:    "未知工具: " + call.Name,
				})
				continue
			}
			output, err := tool.InvokableRun(ctx, call.Arguments)
			if err != nil {
				if ctx.Err() != nil {
					return "", "", ctx.Err()
				}
				output = "工具执行失败: " + err.Error()
			}
			conversation = append(conversation, chatMessage{
				Role:       "tool",
				ToolCallID: call.ID,
				ToolName:   call.Name,
				Content:    output,
			})
		}
	}
	return "", "", errExceedMaxIterations
}

// agentErrorText 生成可展示的 agent 回退原因，折叠换行并截断内部细节。
func agentErrorText(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, errExceedMaxIterations) {
		return "推理步数超出上限"
	}
	return truncateText(strings.Join(strings.Fields(err.Error()), " "), 200)
}
