package webui_test

import (
	"bytes"
	"compress/gzip"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/onprs/OCS-Tiku/internal/app"
	"github.com/onprs/OCS-Tiku/internal/webui"
)

func TestEmbeddedWebUI(t *testing.T) {
	embedded, err := webui.FS()
	if err != nil {
		t.Fatal(err)
	}
	assets, err := app.LoadFrontend(embedded, "")
	if err != nil {
		t.Fatal(err)
	}
	index, err := fs.ReadFile(assets, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(app.NewAssetHandler(assets))
	t.Cleanup(web.Close)

	for _, route := range []string{"/", "/records", "/settings"} {
		t.Run(route, func(t *testing.T) {
			resp, err := http.Get(web.URL + route)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			body, err := io.ReadAll(resp.Body)
			if err != nil || resp.StatusCode != http.StatusOK || !bytes.Equal(body, index) {
				t.Fatalf("内置页面响应异常: 状态=%d，错误=%v", resp.StatusCode, err)
			}
			if resp.Header.Get("Cache-Control") != "no-cache, no-store, must-revalidate" {
				t.Fatal("页面缺少缓存控制")
			}
		})
	}

	t.Run("wasm_exec.js 与分段 HEAD 请求", func(t *testing.T) {
		want, err := fs.ReadFile(assets, "wasm_exec.js")
		if err != nil {
			t.Fatalf("内置网页缺少 wasm_exec.js，请先运行 bash scripts/build-web.sh: %v", err)
		}
		resp, err := http.Get(web.URL + "/wasm_exec.js")
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK || !bytes.Equal(body, want) {
			t.Fatalf("wasm_exec.js 响应异常: 状态=%d，错误=%v", resp.StatusCode, err)
		}
		if !strings.Contains(resp.Header.Get("Content-Type"), "javascript") {
			t.Fatalf("脚本类型异常: %s", resp.Header.Get("Content-Type"))
		}

		req, err := http.NewRequest(http.MethodGet, web.URL+"/wasm_exec.js", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Range", "bytes=0-15")
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		part, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusPartialContent || !bytes.Equal(part, want[:16]) {
			t.Fatalf("分段请求异常: 状态=%d，错误=%v", resp.StatusCode, err)
		}

		resp, err = http.Head(web.URL + "/wasm_exec.js")
		if err != nil {
			t.Fatal(err)
		}
		headBody, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK || len(headBody) != 0 || resp.ContentLength != int64(len(want)) {
			t.Fatalf("HEAD 请求异常: 状态=%d，长度=%d，错误=%v", resp.StatusCode, resp.ContentLength, err)
		}
	})

	t.Run("app.wasm 支持 gzip 预压缩与自动解压回退", func(t *testing.T) {
		gzRaw, err := fs.ReadFile(assets, "app.wasm.gz")
		if err != nil {
			t.Fatalf("内置网页缺少 app.wasm.gz，请先运行 bash scripts/build-web.sh: %v", err)
		}
		// 显式携带 Accept-Encoding: gzip 且关闭 Go 客户端自动解压，校验透传预压缩流。
		noAutoDecompress := &http.Client{Transport: &http.Transport{DisableCompression: true}}
		req, err := http.NewRequest(http.MethodGet, web.URL+"/app.wasm", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Accept-Encoding", "gzip")
		resp, err := noAutoDecompress.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("gzip 响应异常: 状态=%d，错误=%v", resp.StatusCode, err)
		}
		if resp.Header.Get("Content-Type") != "application/wasm" || resp.Header.Get("Content-Encoding") != "gzip" {
			t.Fatalf("WASM 响应头异常: type=%q encoding=%q", resp.Header.Get("Content-Type"), resp.Header.Get("Content-Encoding"))
		}
		if !bytes.Equal(body, gzRaw) {
			t.Fatal("未直接复用预压缩的 app.wasm.gz")
		}

		// 不接受 gzip 时，服务端自动解压并返回标准 WASM 魔数。
		reqPlain, err := http.NewRequest(http.MethodGet, web.URL+"/app.wasm", nil)
		if err != nil {
			t.Fatal(err)
		}
		respPlain, err := noAutoDecompress.Do(reqPlain)
		if err != nil {
			t.Fatal(err)
		}
		plainBody, err := io.ReadAll(respPlain.Body)
		respPlain.Body.Close()
		if err != nil || respPlain.StatusCode != http.StatusOK {
			t.Fatalf("解压回退响应异常: 状态=%d，错误=%v", respPlain.StatusCode, err)
		}
		if respPlain.Header.Get("Content-Encoding") != "" || respPlain.Header.Get("Content-Type") != "application/wasm" {
			t.Fatalf("解压回退头异常: type=%q encoding=%q", respPlain.Header.Get("Content-Type"), respPlain.Header.Get("Content-Encoding"))
		}
		if len(plainBody) < 4 || !bytes.Equal(plainBody[:4], []byte{0x00, 'a', 's', 'm'}) {
			t.Fatal("解压后的 app.wasm 缺少标准 WASM 魔数")
		}
		zr, err := gzip.NewReader(bytes.NewReader(gzRaw))
		if err != nil {
			t.Fatal(err)
		}
		wantPlain, err := io.ReadAll(zr)
		zr.Close()
		if err != nil || !bytes.Equal(plainBody, wantPlain) {
			t.Fatal("解压后的 app.wasm 内容与原始压缩包不一致")
		}
	})

	for _, route := range []string{"/missing.js", "/assets/missing", "/api/missing"} {
		t.Run(route, func(t *testing.T) {
			resp, err := http.Get(web.URL + route)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusNotFound {
				t.Fatalf("缺失资源状态=%d，期望 404", resp.StatusCode)
			}
		})
	}
}

func TestExternalFrontend(t *testing.T) {
	dir := t.TempDir()
	if _, err := app.LoadFrontend(nil, dir); err == nil {
		t.Fatal("缺少首页时应返回错误")
	}
	indexPath := filepath.Join(dir, "index.html")
	if err := os.Mkdir(indexPath, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := app.LoadFrontend(nil, dir); err == nil {
		t.Fatal("首页为目录时应返回错误")
	}
	if err := os.Remove(indexPath); err != nil {
		t.Fatal(err)
	}
	want := []byte("<html>自定义网页</html>")
	if err := os.WriteFile(indexPath, want, 0600); err != nil {
		t.Fatal(err)
	}
	assets, err := app.LoadFrontend(nil, dir)
	if err != nil {
		t.Fatal(err)
	}
	body, err := fs.ReadFile(assets, "index.html")
	if err != nil || !bytes.Equal(body, want) {
		t.Fatalf("未使用指定目录的网页: %v", err)
	}
}
