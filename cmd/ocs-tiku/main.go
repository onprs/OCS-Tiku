package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/onprs/OCS-Tiku/internal/app"
	"github.com/onprs/OCS-Tiku/internal/webui"
)

// version 由发布构建写入。
var version = "dev"

func main() {
	dataDir := flag.String("data-dir", ".", "配置、数据库、图片和模型库缓存目录")
	frontendDir := flag.String("frontend-dir", "", "使用指定目录的网页文件（默认使用内置网页）")
	listen := flag.String("listen", "", "监听地址（覆盖配置文件）")
	showVersion := flag.Bool("version", false, "显示版本号并退出")
	flag.Parse()

	if *showVersion {
		fmt.Printf("OCS-Tiku %s\n", version)
		return
	}

	embedded, err := webui.FS()
	if err != nil {
		log.Fatal(err)
	}
	rt, err := app.Open(app.Options{
		DataDir:     *dataDir,
		Listen:      *listen,
		Assets:      embedded,
		FrontendDir: *frontendDir,
		Version:     version,
	})
	if err != nil {
		log.Fatal(err)
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigCh
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = rt.Close(ctx)
	}()

	log.Printf("OCS 题库服务: %s", rt.BaseURL())
	if err := rt.Serve(); err != nil {
		log.Fatal(err)
	}
}
