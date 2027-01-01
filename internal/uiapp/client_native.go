//go:build !js

package uiapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type httpClient struct {
	baseURL string
	client  *http.Client
}

// NewHTTPClient 创建连接指定服务地址的原生 HTTP 客户端。
func NewHTTPClient(baseURL string) Client {
	return &httpClient{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		client: &http.Client{
			Timeout:   60 * time.Second,
			Transport: &http.Transport{Proxy: nil}, // 回环本地调用不走环境代理
		},
	}
}

func (c *httpClient) doJSON(ctx context.Context, method, path string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errResp struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &errResp) == nil && strings.TrimSpace(errResp.Error) != "" {
			return errors.New(errResp.Error)
		}
		return fmt.Errorf("请求失败 (%d)", resp.StatusCode)
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

func (c *httpClient) GetInfo(ctx context.Context) (AppInfo, error) {
	var out AppInfo
	err := c.doJSON(ctx, http.MethodGet, "/api/info", nil, &out)
	return out, err
}

func (c *httpClient) GetDashboard(ctx context.Context) (DashboardData, error) {
	var out DashboardData
	err := c.doJSON(ctx, http.MethodGet, "/api/dashboard", nil, &out)
	return out, err
}

func (c *httpClient) GetOCSConfig(ctx context.Context) (string, error) {
	var raw any
	if err := c.doJSON(ctx, http.MethodGet, "/api/config", nil, &raw); err != nil {
		return "", err
	}
	formatted, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return "", err
	}
	return string(formatted), nil
}

func (c *httpClient) GetRecords(ctx context.Context, page, limit int, query, status string) (RecordsResponse, error) {
	q := url.Values{}
	q.Set("page", fmt.Sprintf("%d", page))
	q.Set("limit", fmt.Sprintf("%d", limit))
	if strings.TrimSpace(query) != "" {
		q.Set("q", strings.TrimSpace(query))
	}
	if status != "" && status != "all" {
		q.Set("status", status)
	}
	var out RecordsResponse
	err := c.doJSON(ctx, http.MethodGet, "/api/records?"+q.Encode(), nil, &out)
	return out, err
}

func (c *httpClient) GetRecord(ctx context.Context, id int64) (RecordDetail, error) {
	var out RecordDetail
	err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("/api/records/%d", id), nil, &out)
	return out, err
}

func (c *httpClient) SearchQuestion(ctx context.Context, req SearchRequest) (SearchResponse, error) {
	var out SearchResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/search", req, &out)
	return out, err
}

func (c *httpClient) GetSettings(ctx context.Context) (SettingsData, error) {
	var out SettingsData
	err := c.doJSON(ctx, http.MethodGet, "/api/settings", nil, &out)
	return out, err
}

func (c *httpClient) CreateService(ctx context.Context, id string, service ServiceConfig) error {
	return c.doJSON(ctx, http.MethodPost, "/api/services/"+url.PathEscape(id), service, nil)
}

func (c *httpClient) UpdateService(ctx context.Context, id string, service ServiceConfig) error {
	return c.doJSON(ctx, http.MethodPut, "/api/services/"+url.PathEscape(id), service, nil)
}

func (c *httpClient) DeleteService(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodDelete, "/api/services/"+url.PathEscape(id), nil, nil)
}

func (c *httpClient) UpdateAnswer(ctx context.Context, answer AnswerConfig) error {
	return c.doJSON(ctx, http.MethodPut, "/api/settings/answer", answer, nil)
}

func (c *httpClient) UpdateServer(ctx context.Context, host string, port int) error {
	return c.doJSON(ctx, http.MethodPut, "/api/settings/server", map[string]any{"host": host, "port": port}, nil)
}

func (c *httpClient) GetCapability(ctx context.Context, model ModelConfig) (Capability, error) {
	q := url.Values{}
	q.Set("service", model.Service)
	q.Set("model", model.Model)
	q.Set("vision", model.Vision)
	q.Set("tool_call", model.ToolCall)
	var out Capability
	err := c.doJSON(ctx, http.MethodGet, "/api/capability?"+q.Encode(), nil, &out)
	return out, err
}

func (c *httpClient) GetModelList(ctx context.Context, vendor string) ([]ModelEntry, error) {
	var out ModelListResponse
	err := c.doJSON(ctx, http.MethodGet, "/api/models/list?vendor="+url.QueryEscape(vendor), nil, &out)
	return out.Models, err
}

func (c *httpClient) TestModel(ctx context.Context, kind string, model ModelConfig) error {
	return c.doJSON(ctx, http.MethodPost, "/api/test/"+url.PathEscape(kind), model, nil)
}

func (c *httpClient) UpdateModels(ctx context.Context) (UpdateModelsResponse, error) {
	var out UpdateModelsResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/models/update", nil, &out)
	return out, err
}

func (c *httpClient) FetchBytes(ctx context.Context, path string) ([]byte, error) {
	target := path
	if !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
		if !strings.HasPrefix(target, "/") {
			target = "/" + target
		}
		target = c.baseURL + target
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("资源加载失败 (%d)", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 16<<20))
}
