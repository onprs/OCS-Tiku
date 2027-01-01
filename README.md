# OCS 题库

本地或服务器运行的 OCS 大模型题库服务。接收题目与选项，调用已配置的模型返回答案，并在桌面窗口或网页中查看请求记录、统计和模型设置。

## 安装与启动

从 [Releases](https://github.com/onprs/OCS-Tiku/releases/latest) 按使用方式下载对应文件，无需安装 Go 或 Node.js。

### 桌面客户端（推荐日常本机使用）

启动后自动打开管理窗口并在本地启动题库服务，关闭窗口后最小化到系统托盘保持常驻。托盘菜单支持快速打开主窗口、复制 OCS 题库配置、在浏览器中打开、打开数据目录及设置开机自动启动。配置文件与数据库保存在系统应用数据目录。

- **Windows**：下载安装程序 `ocs-tiku-setup-*-amd64.exe`（或 `arm64`）安装，或直接运行独立桌面程序 `ocs-tiku-desktop-*-windows-*.exe`。
- **Linux**：下载 `.deb` 安装包（`sudo apt install ./ocs-tiku_*.deb`）或 `.AppImage`（赋予可执行权限后直接运行）。Linux 桌面端需要系统具备 GTK 4.6 及以上版本（如 Ubuntu 22.04+、Debian 12+、Fedora、Arch Linux）。

### 单二进制（适合服务器部署与便携运行）

无桌面图形依赖，覆盖 Windows、Linux、macOS 的 `amd64` 与 `arm64` 架构。将 `ocs-tiku-<版本>-<系统>-<架构>` 放入可写目录并重命名为 `ocs-tiku.exe`（Windows）或 `ocs-tiku`（Linux/macOS），在终端启动：

Windows（PowerShell）：

```powershell
.\ocs-tiku.exe
```

Linux / macOS：

```sh
chmod +x ocs-tiku
./ocs-tiku
```

在浏览器中打开 `http://127.0.0.1:8000` 即可使用。首次启动会在当前目录创建 `config.yaml` 和 `ocs-tiku.db`。服务器部署可通过 `-listen 0.0.0.0:8000` 与 `-data-dir /path/to/data` 指定监听地址和数据目录。

### 从源码构建与启动

需要 Git 与 Go 1.27.3 或更高版本。

```sh
git clone https://github.com/onprs/OCS-Tiku.git
cd OCS-Tiku
bash scripts/build-web.sh
go run ./cmd/ocs-tiku
```

启动桌面客户端：

```sh
go run ./cmd/ocs-tiku-desktop
```

## 配置

在「系统设置 · 模型服务」中添加模型服务。常用厂商（OpenAI、Anthropic、Google、DeepSeek、Kimi、智谱、通义千问、火山方舟、硅基流动、Ollama 等）已内置端点，填入密钥即可；其他服务可自选协议并填写地址。

在「答题模型」中选择回答模型。模型能力会自动识别，无法识别时可手动标注。图片处理方式由此决定：

- 回答模型支持图片：题目图片直接交给回答模型
- 回答模型不支持图片：由图片转述模型先把图片转换为文字描述
- 两者都不具备：含图片的题目返回错误

每张模型卡片都可以用「测试连通性」检查配置。模型能力数据来自 models.dev，可在页面底部更新。

「答题设置」中可以调整温度、异常重试次数与 Agent 模式。模型调用失败或答案不符合当前题型要求时会自动重试，重试过程记录在同一条答题记录中。开启 Agent 模式后，模型会分步推理并使用历史题目检索工具辅助作答，适合需要多步确认的题目；该模式要求回答模型支持工具调用，作答失败时会自动回退到普通方式。

「服务设置」中可以查看当前监听地址与版本，并修改监听主机与端口（重启后生效）。「数据看板」与「题库记录」均提供「测试答题」入口，支持直接发起模拟题目测试并查看完整解析与用量；记录列表支持关键词搜索与状态筛选。

每条记录的详情会列出本次答题的模型调用次数、Token 用量与耗时，数据看板汇总当日与累计用量。

在「数据看板」复制 OCS 题库配置（桌面版也可从托盘菜单直接复制），粘贴到 OCS 脚本的题库配置中。升级后请重新复制并保存题库配置，以使用 OCS 的图片题优化功能。

## 环境变量

| 变量 | 说明 |
| --- | --- |
| `OCS_PORT` | 监听端口 |
| `OCS_ANSWER_SERVICE` / `OCS_ANSWER_MODEL` | 回答模型的服务标识与模型名称 |
| `OCS_ANSWER_API_KEY` / `OCS_ANSWER_BASE_URL` | 回答模型所用服务的密钥与地址 |
| `OCS_CAPTION_SERVICE` / `OCS_CAPTION_MODEL` | 图片转述模型的服务标识与模型名称 |
| `OCS_CAPTION_API_KEY` / `OCS_CAPTION_BASE_URL` | 图片转述模型所用服务的密钥与地址 |
