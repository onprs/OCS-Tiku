package webui

import (
	"embed"
	"io/fs"
)

// embeddedDist 包含由 Go Native UI 编译生成的浏览器端静态资源（index.html、wasm_exec.js、app.wasm.gz）。
//
//go:embed all:dist
var embeddedDist embed.FS

// FS 返回内置的浏览器端静态资源文件系统。
func FS() (fs.FS, error) {
	return fs.Sub(embeddedDist, "dist")
}
