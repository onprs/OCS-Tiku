# OCS-Tiku 开发维护约定

本目录是 OCS-Tiku 的 Git 根目录。项目仓库为 https://github.com/onprs/OCS-Tiku.git ，默认开发分支为 `main`。

## 上游参考

- OCS 网课助手官方代码仓库：https://github.com/ocsjs/ocsjs 。官方文档：https://docs.ocsjs.com/ 。修改 OCS 题库配置、脚本对接和请求格式时，先对照对应版本的官方仓库和文档，再验证本项目接口；不要仅凭旧实现推断当前协议。
- OCS 官方仓库用于参考实现，不能作为本项目的推送目标。`origin` 应指向本项目仓库。

## 项目结构与验证

- 项目为纯 Go 单技术栈（需要 Go 1.27.3+），无 Node.js 前端工具链与 CGO 依赖。
- `internal/app/` 是零图形依赖的核心业务引擎：`runtime.go` 管理启动与关闭生命周期，`server.go` 提供题库搜索、配置、记录与预压缩 WASM 静态页面接口，`solver.go`、`preprocess.go`、`prompt.go`、`question.go`、`model.go`、`providers.go`、`agent.go`、`tools.go`、`usage.go` 使用纯 Go 标准库实现 4 种模型协议、单工具 ReAct 循环与用量记录，`capability.go` 合并模型库推断与手动标注，`services.go` 定义预置服务模板，`store.go` 使用纯 Go SQLite，`history.go` 维护历史检索倒排索引与迁移，`config.go` 读写配置。
- `internal/catalog/` 维护模型能力索引：内置 models.dev 快照、本地缓存与 ETag 条件更新；`tools/snapshot/` 生成内置快照。
- `internal/uiapp/` 基于 `github.com/egoist/mygo/ui` 实现纯 Go 原生界面（桌面 GPU 渲染与浏览器 WASM 共用一套代码）；`internal/webui/` 嵌入由 `cmd/ocs-tiku-web/` 编译生成的浏览器端静态资源（`index.html`、`wasm_exec.js`、`app.wasm.gz`）；`internal/e2e/` 串联真实后端与 `ui.NewTester` 进行全链路集成测试。
- `cmd/ocs-tiku/` 是零图形依赖的单二进制服务器/命令行入口；`cmd/ocs-tiku-desktop/` 是 MyGo 原生桌面入口（主窗口、系统托盘、单实例、开机自启与用户数据目录）；`cmd/ocs-tiku-web/` 是浏览器 WASM 编译入口；`tools/icon/` 生成应用与托盘图标。`legacy/python/` 是旧实现归档，不参与新版启动。
- 运行测试或构建前，先运行 `bash scripts/build-web.sh` 生成 `internal/webui/dist/` 中的 WASM 产物，再运行 `go test -count=1 ./...` 和 `go vet ./...`。浏览器端 WASM 回归使用 `python3 scripts/test-wasm-browser.py <单二进制路径>`（需要 Chrome 或 Chromium，可用 `CHROME_BIN` 指定）。涉及行为修改时补充相应测试，检查结果有警告或失败时如实记录。
- 公开安装和使用见 `README.md`。公开说明不能依赖维护者的本机路径、代理或账号。
- 协议与厂商是两个维度：协议决定调用组件与消息编码，厂商决定能力元数据归属与私有扩展，不要混作一个字段。

## 发布维护

- Release 产物包含两类形态：
  1. 零图形依赖单二进制（覆盖 Windows、Linux、macOS 的 amd64 与 arm64，内置浏览器 WASM 管理端）；
  2. MyGo 原生桌面客户端（`mygo.json` 配置 `linux.webview: false`，Linux 产出 `.deb` 与 `.AppImage`，Windows 产出独立 `.exe` 及配合 NSIS 生成的 setup 安装器）。
- 本地发布构建在 Linux 维护环境执行，需要 Bash、Go 1.27.3+、`gzip`、`sha256sum`（构建 Windows 安装器时另需 `nsis`）。运行 `bash scripts/build-release.sh v主版本.次版本.修订版本`，产物及 `SHA256SUMS` 写入 `dist/对应版本/`。
- 使用 `python3 scripts/check-release.py 可执行文件 版本号` 在空目录中检查本机平台单二进制启动行为，使用 `python3 scripts/test-wasm-browser.py 可执行文件` 验证浏览器端 WASM 加载与路由闭环；该检查只证明当前平台的运行行为。
- 每次发布在 `docs/releases/对应版本.md` 编写面向用户的功能说明。推送版本标签会触发 `.github/workflows/release.yml`，完成测试、构建、启动验证、浏览器 WASM 闭环验证和 `.deb` 元数据检查后自动发布 GitHub Release；也可手动运行该工作流并指定现有标签，重试尚未完成的发布。
- `-frontend-dir` 可在维护时覆盖内置网页；公开用户默认直接运行下载的可执行文件或桌面安装包。

## 提交与同步

- 不提交真实 API Key、`.env`、`config.yaml`、数据库、日志、下载图片、证书或本机调试产物。示例配置只使用占位值。
- 提交前检查 `.gitignore`、`git status --short`、`git diff --cached --name-only` 和暂存内容。每批修改完成后在本仓库提交并推送 `origin/main`；先核对远端状态，不强制推送。推送失败则保留本地提交并说明未同步状态。
