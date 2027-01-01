package uiapp

import "context"

// Client 抽象管理界面与 OCS-Tiku 后端服务之间的通信，桌面端走原生 HTTP，浏览器端走 fetch。
type Client interface {
	GetInfo(ctx context.Context) (AppInfo, error)
	GetDashboard(ctx context.Context) (DashboardData, error)
	GetOCSConfig(ctx context.Context) (string, error)
	GetRecords(ctx context.Context, page, limit int, query, status string) (RecordsResponse, error)
	GetRecord(ctx context.Context, id int64) (RecordDetail, error)
	SearchQuestion(ctx context.Context, req SearchRequest) (SearchResponse, error)
	GetSettings(ctx context.Context) (SettingsData, error)
	CreateService(ctx context.Context, id string, service ServiceConfig) error
	UpdateService(ctx context.Context, id string, service ServiceConfig) error
	DeleteService(ctx context.Context, id string) error
	UpdateAnswer(ctx context.Context, answer AnswerConfig) error
	UpdateServer(ctx context.Context, host string, port int) error
	GetCapability(ctx context.Context, model ModelConfig) (Capability, error)
	GetModelList(ctx context.Context, vendor string) ([]ModelEntry, error)
	TestModel(ctx context.Context, kind string, model ModelConfig) error
	UpdateModels(ctx context.Context) (UpdateModelsResponse, error)
	FetchBytes(ctx context.Context, path string) ([]byte, error)
}
