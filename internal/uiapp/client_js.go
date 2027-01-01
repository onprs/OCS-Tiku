//go:build js && wasm

package uiapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"syscall/js"
)

type browserClient struct{}

// NewBrowserClient 创建基于浏览器原生 fetch 的客户端，避免在 WASM 中引入 net/http。
func NewBrowserClient() Client {
	return &browserClient{}
}

func awaitPromise(ctx context.Context, promise js.Value) (js.Value, error) {
	type outcome struct {
		val js.Value
		err error
	}
	ch := make(chan outcome, 1)
	var onResolve, onReject js.Func
	onResolve = js.FuncOf(func(_ js.Value, args []js.Value) any {
		var v js.Value
		if len(args) > 0 {
			v = args[0]
		}
		ch <- outcome{val: v}
		return nil
	})
	onReject = js.FuncOf(func(_ js.Value, args []js.Value) any {
		msg := "网络请求失败"
		if len(args) > 0 && !args[0].IsUndefined() && !args[0].IsNull() {
			if m := args[0].Get("message"); m.Type() == js.TypeString && m.String() != "" {
				msg = m.String()
			} else {
				msg = args[0].String()
			}
		}
		ch <- outcome{err: errors.New(msg)}
		return nil
	})
	defer onResolve.Release()
	defer onReject.Release()
	promise.Call("then", onResolve, onReject)
	select {
	case <-ctx.Done():
		return js.Undefined(), ctx.Err()
	case res := <-ch:
		return res.val, res.err
	}
}

func (c *browserClient) fetchRaw(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	opts := js.Global().Get("Object").New()
	opts.Set("method", method)
	opts.Set("cache", "no-store")
	if body != nil {
		headers := js.Global().Get("Object").New()
		headers.Set("Content-Type", "application/json")
		opts.Set("headers", headers)
		opts.Set("body", string(body))
	}
	resp, err := awaitPromise(ctx, js.Global().Call("fetch", path, opts))
	if err != nil {
		return 0, nil, err
	}
	status := resp.Get("status").Int()
	buf, err := awaitPromise(ctx, resp.Call("arrayBuffer"))
	if err != nil {
		return status, nil, err
	}
	arr := js.Global().Get("Uint8Array").New(buf)
	data := make([]byte, arr.Get("byteLength").Int())
	js.CopyBytesToGo(data, arr)
	return status, data, nil
}

func (c *browserClient) doJSON(ctx context.Context, method, path string, body any, out any) error {
	var raw []byte
	if body != nil {
		var err error
		raw, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	status, data, err := c.fetchRaw(ctx, method, path, raw)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		var errResp struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &errResp) == nil && strings.TrimSpace(errResp.Error) != "" {
			return errors.New(errResp.Error)
		}
		return fmt.Errorf("请求失败 (%d)", status)
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

func (c *browserClient) GetInfo(ctx context.Context) (AppInfo, error) {
	var out AppInfo
	err := c.doJSON(ctx, "GET", "/api/info", nil, &out)
	return out, err
}

func (c *browserClient) GetDashboard(ctx context.Context) (DashboardData, error) {
	var out DashboardData
	err := c.doJSON(ctx, "GET", "/api/dashboard", nil, &out)
	return out, err
}

func (c *browserClient) GetOCSConfig(ctx context.Context) (string, error) {
	var raw any
	if err := c.doJSON(ctx, "GET", "/api/config", nil, &raw); err != nil {
		return "", err
	}
	formatted, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return "", err
	}
	return string(formatted), nil
}

func (c *browserClient) GetRecords(ctx context.Context, page, limit int, query, status string) (RecordsResponse, error) {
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
	err := c.doJSON(ctx, "GET", "/api/records?"+q.Encode(), nil, &out)
	return out, err
}

func (c *browserClient) GetRecord(ctx context.Context, id int64) (RecordDetail, error) {
	var out RecordDetail
	err := c.doJSON(ctx, "GET", fmt.Sprintf("/api/records/%d", id), nil, &out)
	return out, err
}

func (c *browserClient) SearchQuestion(ctx context.Context, req SearchRequest) (SearchResponse, error) {
	var out SearchResponse
	err := c.doJSON(ctx, "POST", "/api/search", req, &out)
	return out, err
}

func (c *browserClient) GetSettings(ctx context.Context) (SettingsData, error) {
	var out SettingsData
	err := c.doJSON(ctx, "GET", "/api/settings", nil, &out)
	return out, err
}

func (c *browserClient) CreateService(ctx context.Context, id string, service ServiceConfig) error {
	return c.doJSON(ctx, "POST", "/api/services/"+url.PathEscape(id), service, nil)
}

func (c *browserClient) UpdateService(ctx context.Context, id string, service ServiceConfig) error {
	return c.doJSON(ctx, "PUT", "/api/services/"+url.PathEscape(id), service, nil)
}

func (c *browserClient) DeleteService(ctx context.Context, id string) error {
	return c.doJSON(ctx, "DELETE", "/api/services/"+url.PathEscape(id), nil, nil)
}

func (c *browserClient) UpdateAnswer(ctx context.Context, answer AnswerConfig) error {
	return c.doJSON(ctx, "PUT", "/api/settings/answer", answer, nil)
}

func (c *browserClient) UpdateServer(ctx context.Context, host string, port int) error {
	return c.doJSON(ctx, "PUT", "/api/settings/server", map[string]any{"host": host, "port": port}, nil)
}

func (c *browserClient) GetCapability(ctx context.Context, model ModelConfig) (Capability, error) {
	q := url.Values{}
	q.Set("service", model.Service)
	q.Set("model", model.Model)
	q.Set("vision", model.Vision)
	q.Set("tool_call", model.ToolCall)
	var out Capability
	err := c.doJSON(ctx, "GET", "/api/capability?"+q.Encode(), nil, &out)
	return out, err
}

func (c *browserClient) GetModelList(ctx context.Context, vendor string) ([]ModelEntry, error) {
	var out ModelListResponse
	err := c.doJSON(ctx, "GET", "/api/models/list?vendor="+url.QueryEscape(vendor), nil, &out)
	return out.Models, err
}

func (c *browserClient) TestModel(ctx context.Context, kind string, model ModelConfig) error {
	return c.doJSON(ctx, "POST", "/api/test/"+url.PathEscape(kind), model, nil)
}

func (c *browserClient) UpdateModels(ctx context.Context) (UpdateModelsResponse, error) {
	var out UpdateModelsResponse
	err := c.doJSON(ctx, "POST", "/api/models/update", nil, &out)
	return out, err
}

func (c *browserClient) FetchBytes(ctx context.Context, path string) ([]byte, error) {
	status, data, err := c.fetchRaw(ctx, "GET", path, nil)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("资源加载失败 (%d)", status)
	}
	return data, nil
}
