package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/onprs/OCS-Tiku/internal/catalog"
)

// Options 配置 OCS 题库核心服务运行时。
type Options struct {
	DataDir     string
	Listen      string
	Assets      fs.FS
	FrontendDir string
	Version     string
}

// Runtime 管理题库服务的存储、监听端口与 HTTP 服务器生命周期。
type Runtime struct {
	Server    *Server
	dataDir   string
	listener  net.Listener
	httpSrv   *http.Server
	address   string
	closeOnce sync.Once
}

// LoadFrontend 加载网页静态资源，指定 dir 时覆盖内置资源。
func LoadFrontend(defaultFS fs.FS, dir string) (fs.FS, error) {
	assets := defaultFS
	if dir != "" {
		assets = os.DirFS(dir)
	}
	if assets == nil {
		return nil, errors.New("未提供网页资源")
	}
	index, err := fs.Stat(assets, "index.html")
	if err != nil {
		return nil, fmt.Errorf("无法读取网页首页: %w", err)
	}
	if !index.Mode().IsRegular() {
		return nil, errors.New("网页首页必须是普通文件")
	}
	return assets, nil
}

// refreshModels 在后台检查模型库更新，同一天内不重复检查，失败不影响服务。
func refreshModels(store *catalog.Store) {
	status := store.Status()
	if status.Checked != "" {
		if checked, err := time.Parse(time.RFC3339, status.Checked); err == nil && time.Since(checked) < 24*time.Hour {
			return
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	changed, err := store.Update(ctx)
	if err != nil {
		log.Printf("模型库更新检查失败: %v", err)
		return
	}
	if changed {
		current := store.Status()
		log.Printf("模型库已更新: %d 个厂商，%d 条模型", current.Vendors, current.Entries)
	}
}

// Open 初始化配置、数据库、图片处理、模型库并绑定监听端口。
func Open(opts Options) (*Runtime, error) {
	dataDir := opts.DataDir
	if dataDir == "" {
		dataDir = "."
	}
	var assets fs.FS
	if opts.Assets != nil || opts.FrontendDir != "" {
		var err error
		assets, err = LoadFrontend(opts.Assets, opts.FrontendDir)
		if err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return nil, fmt.Errorf("无法创建数据目录: %w", err)
	}
	config, err := loadConfig(filepath.Join(dataDir, "config.yaml"))
	if err != nil {
		return nil, err
	}
	cfg := config.snapshot()
	address := opts.Listen
	if address == "" {
		address = fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	}
	if _, _, err := net.SplitHostPort(address); err != nil {
		return nil, fmt.Errorf("监听地址无效: %w", err)
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return nil, fmt.Errorf("无法监听 %s: %w", address, err)
	}
	store, err := openStore(filepath.Join(dataDir, "ocs-tiku.db"))
	if err != nil {
		listener.Close()
		return nil, err
	}
	images, err := newImageProcessor(filepath.Join(dataDir, "images"))
	if err != nil {
		store.close()
		listener.Close()
		return nil, err
	}
	modelCatalog, err := catalog.Open(dataDir)
	if err != nil {
		store.close()
		listener.Close()
		return nil, err
	}
	actualAddr := listener.Addr().String()
	models := newModelClient()
	server := &Server{
		config:   config,
		store:    store,
		models:   models,
		catalog:  modelCatalog,
		solver:   &Solver{config: config, models: models, images: images, catalog: modelCatalog, store: store},
		assets:   assets,
		imageDir: images.dir,
		address:  actualAddr,
		version:  opts.Version,
	}
	go refreshModels(modelCatalog)
	return &Runtime{
		Server:   server,
		dataDir:  dataDir,
		listener: listener,
		httpSrv:  &http.Server{Handler: server.handler()},
		address:  actualAddr,
	}, nil
}

// Address 返回服务实际监听地址（host:port）。
func (r *Runtime) Address() string {
	return r.address
}

// BaseURL 返回服务的 HTTP 基础地址。
func (r *Runtime) BaseURL() string {
	return "http://" + r.address
}

// DataDir 返回当前运行的数据目录。
func (r *Runtime) DataDir() string {
	return r.dataDir
}

// OCSConfigJSON 返回格式化的 OCS 题库配置 JSON，供快捷复制使用。
func (r *Runtime) OCSConfigJSON() string {
	raw, err := json.MarshalIndent(r.Server.ocsConfigValue(), "", "  ")
	if err != nil {
		return "[]"
	}
	return string(raw)
}

// Serve 阻塞运行 HTTP 服务，直到收到关闭信号或出现监听错误。
func (r *Runtime) Serve() error {
	err := r.httpSrv.Serve(r.listener)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// StartBackground 在后台 goroutine 启动 HTTP 服务，返回退出错误通道。
func (r *Runtime) StartBackground() <-chan error {
	done := make(chan error, 1)
	go func() {
		done <- r.Serve()
	}()
	return done
}

// Close 优雅停止 HTTP 服务并关闭数据库。
func (r *Runtime) Close(ctx context.Context) error {
	var closeErr error
	r.closeOnce.Do(func() {
		if ctx == nil {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
		}
		if err := r.httpSrv.Shutdown(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
			closeErr = err
		}
		if r.Server != nil && r.Server.store != nil {
			if err := r.Server.store.close(); err != nil && closeErr == nil {
				closeErr = err
			}
		}
	})
	return closeErr
}
