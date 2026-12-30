package app

import (
	"context"
	"log"
	"time"
)

// callInfo 描述一次模型调用的归属，随 context 传给用量记录器。
type callInfo struct {
	RecordID int64
	Slot     string
	Vendor   string
	Protocol string
	Model    string
}

type callRecorder func(usage tokenUsage, latency time.Duration, err error)

type callRecorderKey struct{}
type recordIDKey struct{}

// withRecordID 在 context 中附带答题记录标识。
func withRecordID(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, recordIDKey{}, id)
}

// recordIDFrom 读取 context 中的答题记录标识。
func recordIDFrom(ctx context.Context) int64 {
	id, _ := ctx.Value(recordIDKey{}).(int64)
	return id
}

// recordModelCall 在单次模型调用完成后触发上下文中的用量记录器。
func recordModelCall(ctx context.Context, usage tokenUsage, latency time.Duration, err error) {
	if recorder, ok := ctx.Value(callRecorderKey{}).(callRecorder); ok && recorder != nil {
		recorder(usage, latency, err)
	}
}

// modelContext 为一次模型调用准备带用量记录器的 context。
func (s *Solver) modelContext(ctx context.Context, slot string, service ServiceConfig, model ModelConfig) context.Context {
	info := callInfo{
		RecordID: recordIDFrom(ctx), Slot: slot, Vendor: service.Vendor,
		Protocol: service.Protocol, Model: model.Model,
	}
	recorder := callRecorder(func(usage tokenUsage, latency time.Duration, err error) {
		errText := ""
		if err != nil {
			errText = err.Error()
		}
		s.saveCall(info, usage, latency, errText)
	})
	return context.WithValue(ctx, callRecorderKey{}, recorder)
}

// saveCall 记录一次模型调用结果，失败不影响答题流程。
func (s *Solver) saveCall(info callInfo, usage tokenUsage, latency time.Duration, errText string) {
	if info.RecordID == 0 || s.store == nil {
		return
	}
	start := time.Now().Add(-latency)
	call := ModelCall{
		RecordID: info.RecordID, Slot: info.Slot, Vendor: info.Vendor,
		Protocol: info.Protocol, Model: info.Model, Status: "ok",
		PromptTokens:     usage.PromptTokens,
		CompletionTokens: usage.CompletionTokens,
		TotalTokens:      usage.TotalTokens,
		LatencyMS:        latency.Milliseconds(),
		Timestamp:        start.Format("2006-01-02T15:04:05.000000"),
	}
	if errText != "" {
		call.Status = "error"
		call.Error = truncateText(errText, 500)
	}
	saveCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.store.addModelCall(saveCtx, call); err != nil {
		log.Printf("记录模型调用失败: %v", err)
	}
}
