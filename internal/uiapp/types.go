package uiapp

import (
	"fmt"
	"strings"
	"time"
)

type AppInfo struct {
	Version          string `json:"version"`
	Address          string `json:"address"`
	Host             string `json:"host"`
	Port             int    `json:"port"`
	AnswerModel      string `json:"answer_model"`
	AnswerConfigured bool   `json:"answer_configured"`
}

type SearchRequest struct {
	Title   string `json:"title"`
	Options string `json:"options"`
	Type    string `json:"type"`
}

type SearchResponse struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
	Error    string `json:"error,omitempty"`
}

type Stats struct {
	Total        int    `json:"total"`
	Today        int    `json:"today"`
	AvgTimeMS    int64  `json:"avg_time_ms"`
	SuccessRate  int    `json:"success_rate"`
	AnswerModel  string `json:"answer_model"`
	CaptionModel string `json:"caption_model"`
	TodayTokens  int64  `json:"today_tokens"`
	TotalTokens  int64  `json:"total_tokens"`
}

type DailyCount struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

type DashboardData struct {
	Stats       Stats        `json:"stats"`
	DailyCounts []DailyCount `json:"daily_counts"`
}

type RecordSummary struct {
	ID             int64  `json:"id"`
	Timestamp      string `json:"timestamp"`
	Type           string `json:"type"`
	Status         string `json:"status"`
	ProcessedTitle string `json:"processed_title"`
	Answer         string `json:"answer"`
	TotalTimeMS    int64  `json:"total_time_ms"`
	RetryCount     int    `json:"retry_count,omitempty"`
}

type RecordsResponse struct {
	Records []RecordSummary `json:"records"`
	Total   int             `json:"total"`
	Page    int             `json:"page"`
	Pages   int             `json:"pages"`
}

type ImageInfo struct {
	URL         string `json:"url"`
	Description string `json:"description"`
	Src         string `json:"src"`
	Status      string `json:"status"`
}

type AttemptRecord struct {
	Attempt    int    `json:"attempt"`
	Stage      string `json:"stage"`
	Model      string `json:"model"`
	Status     string `json:"status"`
	Answer     string `json:"answer,omitempty"`
	RawContent string `json:"raw_content,omitempty"`
	Reasoning  string `json:"reasoning,omitempty"`
	Error      string `json:"error,omitempty"`
	LatencyMS  int64  `json:"latency_ms"`
	Timestamp  string `json:"timestamp"`
}

type ModelCall struct {
	ID               int64  `json:"id"`
	RecordID         int64  `json:"record_id"`
	Slot             string `json:"slot"`
	Vendor           string `json:"vendor"`
	Protocol         string `json:"protocol"`
	Model            string `json:"model"`
	PromptTokens     int    `json:"prompt_tokens"`
	CompletionTokens int    `json:"completion_tokens"`
	TotalTokens      int    `json:"total_tokens"`
	LatencyMS        int64  `json:"latency_ms"`
	Status           string `json:"status"`
	Error            string `json:"error,omitempty"`
	Timestamp        string `json:"timestamp"`
}

type RecordDetail struct {
	RecordSummary
	RawTitle         string          `json:"raw_title"`
	RawOptions       string          `json:"raw_options"`
	ProcessedOptions string          `json:"processed_options"`
	Images           []ImageInfo     `json:"images"`
	FinalPrompt      string          `json:"final_prompt"`
	Reasoning        string          `json:"reasoning"`
	RawContent       string          `json:"raw_content"`
	AnswerModel      string          `json:"answer_model"`
	CaptionModel     string          `json:"caption_model"`
	Vision           bool            `json:"vision"`
	AgentError       string          `json:"agent_error,omitempty"`
	Attempts         []AttemptRecord `json:"attempts"`
	Calls            []ModelCall     `json:"calls,omitempty"`
}

type ServiceConfig struct {
	Name     string `json:"name"`
	Protocol string `json:"protocol"`
	BaseURL  string `json:"base_url"`
	APIKey   string `json:"api_key"`
	Vendor   string `json:"vendor,omitempty"`
}

type ModelConfig struct {
	Service         string `json:"service"`
	Model           string `json:"model"`
	Vision          string `json:"vision"`
	ToolCall        string `json:"tool_call"`
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
}

type AgentConfig struct {
	Enabled       bool     `json:"enabled"`
	MaxIterations int      `json:"max_iterations"`
	Tools         []string `json:"tools"`
}

type AnswerConfig struct {
	Temperature float64     `json:"temperature"`
	MaxRetries  int         `json:"max_retries"`
	Answer      ModelConfig `json:"answer"`
	Caption     ModelConfig `json:"caption"`
	Agent       AgentConfig `json:"agent"`
}

type Capability struct {
	Vision    bool   `json:"vision"`
	ToolCall  bool   `json:"tool_call"`
	Reasoning bool   `json:"reasoning"`
	Context   int    `json:"context"`
	Matched   bool   `json:"matched"`
	Method    string `json:"method"`
	Entry     string `json:"entry"`
}

type ServiceTemplate struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Protocol string `json:"protocol"`
	BaseURL  string `json:"base_url"`
	Vendor   string `json:"vendor"`
	Doc      string `json:"doc"`
}

type ProtocolInfo struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type CatalogStatus struct {
	Origin    string `json:"origin"`
	Generated string `json:"generated"`
	Checked   string `json:"checked"`
	Vendors   int    `json:"vendors"`
	Entries   int    `json:"entries"`
}

type SettingsData struct {
	Services   map[string]ServiceConfig `json:"services"`
	Templates  []ServiceTemplate        `json:"templates"`
	Protocols  []ProtocolInfo           `json:"protocols"`
	Answer     AnswerConfig             `json:"answer"`
	Capability map[string]Capability    `json:"capability"`
	Catalog    CatalogStatus            `json:"catalog"`
}

type ModelEntry struct {
	ID       string `json:"ID"`
	Name     string `json:"Name"`
	Vision   bool   `json:"Vision"`
	ToolCall bool   `json:"ToolCall"`
}

type ModelListResponse struct {
	Vendor string       `json:"vendor"`
	Name   string       `json:"name"`
	Models []ModelEntry `json:"models"`
}

type UpdateModelsResponse struct {
	Changed bool          `json:"changed"`
	Catalog CatalogStatus `json:"catalog"`
}

func questionTypeLabel(kind string) string {
	switch kind {
	case "single":
		return "单选题"
	case "multiple":
		return "多选题"
	case "judgement":
		return "判断题"
	case "completion":
		return "填空题"
	case "unknown":
		return "未知"
	default:
		if kind == "" {
			return "未知"
		}
		return kind
	}
}

func callSlotLabel(slot string) string {
	switch slot {
	case "caption":
		return "图片转述"
	case "agent":
		return "Agent"
	case "retry":
		return "重试"
	default:
		return "回答"
	}
}

func attemptStageLabel(stage string) string {
	switch stage {
	case "agent":
		return "Agent"
	case "retry":
		return "重试"
	default:
		return "回答"
	}
}

func attemptStatusLabel(status string) string {
	switch status {
	case "ok":
		return "通过"
	case "invalid":
		return "格式不符"
	default:
		return "调用失败"
	}
}

func formatInt64(v int64) string {
	neg := v < 0
	if neg {
		v = -v
	}
	s := fmt.Sprintf("%d", v)
	n := len(s)
	if n <= 3 {
		if neg {
			return "-" + s
		}
		return s
	}
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	rem := n % 3
	if rem == 0 {
		rem = 3
	}
	b.WriteString(s[:rem])
	for i := rem; i < n; i += 3 {
		b.WriteByte(',')
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

func formatTimestamp(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.Local().Format("2006-01-02 15:04:05")
		}
	}
	for _, layout := range []string{
		"2006-01-02T15:04:05.000000",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
	} {
		if t, err := time.ParseInLocation(layout, raw, time.Local); err == nil {
			return t.Format("2006-01-02 15:04:05")
		}
	}
	return raw
}

func isErrorAnswer(status, answer string) bool {
	upper := strings.ToUpper(strings.TrimSpace(answer))
	return strings.HasPrefix(upper, "ERROR") || (status == "complete" && strings.TrimSpace(answer) == "")
}
