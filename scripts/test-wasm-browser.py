"""使用真实 Chrome Headless 验证单二进制内置的 Go Native UI (WASM) 端到端闭环。"""

import base64
import hashlib
import json
import os
from pathlib import Path
import shutil
import socket
import struct
import subprocess
import sys
import tempfile
import time
import urllib.parse
import urllib.request


def find_chrome():
    candidates = []
    if os.environ.get("CHROME_BIN"):
        candidates.append(os.environ["CHROME_BIN"])
    else:
        candidates.extend([
            "google-chrome", "chromium", "chromium-browser",
            "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
        ])
    for cand in candidates:
        path = shutil.which(cand) if not os.path.isabs(cand) else (cand if os.path.exists(cand) else None)
        if path:
            return path
    raise RuntimeError("需要 Chrome 或 Chromium，可通过 CHROME_BIN 指定浏览器")


class MinimalWS:
    """零依赖最小 RFC6455 客户端，仅用于本地回环 Chrome DevTools Protocol。"""

    def __init__(self, ws_url, timeout=15):
        parsed = urllib.parse.urlparse(ws_url)
        host = parsed.hostname or "127.0.0.1"
        port = parsed.port or 80
        path = parsed.path + (f"?{parsed.query}" if parsed.query else "")
        self.sock = socket.create_connection((host, port), timeout=timeout)
        self.sock.settimeout(timeout)
        key = base64.b64encode(os.urandom(16)).decode()
        handshake = (
            f"GET {path} HTTP/1.1\r\n"
            f"Host: {host}:{port}\r\n"
            f"Upgrade: websocket\r\n"
            f"Connection: Upgrade\r\n"
            f"Sec-WebSocket-Key: {key}\r\n"
            f"Sec-WebSocket-Version: 13\r\n\r\n"
        )
        self.sock.sendall(handshake.encode())
        buf = b""
        while b"\r\n\r\n" not in buf:
            chunk = self.sock.recv(4096)
            if not chunk:
                raise RuntimeError("CDP 握手中断")
            buf += chunk
        header, self._buf = buf.split(b"\r\n\r\n", 1)
        expected = base64.b64encode(
            hashlib.sha1((key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11").encode()).digest()
        ).decode()
        if expected.encode() not in header:
            raise RuntimeError(f"CDP 握手校验失败: {header!r}")

    def _read_exact(self, n):
        while len(self._buf) < n:
            chunk = self.sock.recv(65536)
            if not chunk:
                raise EOFError("WebSocket 连接已关闭")
            self._buf += chunk
        data, self._buf = self._buf[:n], self._buf[n:]
        return data

    def send_text(self, text):
        payload = text.encode("utf-8")
        mask = os.urandom(4)
        header = bytearray([0x81])
        length = len(payload)
        if length < 126:
            header.append(0x80 | length)
        elif length < 65536:
            header.append(0x80 | 126)
            header.extend(struct.pack("!H", length))
        else:
            header.append(0x80 | 127)
            header.extend(struct.pack("!Q", length))
        header.extend(mask)
        masked = bytes(b ^ mask[i % 4] for i, b in enumerate(payload))
        self.sock.sendall(bytes(header) + masked)

    def recv_text(self):
        chunks = []
        while True:
            b1, b2 = self._read_exact(2)
            fin = (b1 & 0x80) != 0
            opcode = b1 & 0x0F
            masked = (b2 & 0x80) != 0
            length = b2 & 0x7F
            if length == 126:
                length = struct.unpack("!H", self._read_exact(2))[0]
            elif length == 127:
                length = struct.unpack("!Q", self._read_exact(8))[0]
            mask = self._read_exact(4) if masked else None
            payload = self._read_exact(length)
            if mask:
                payload = bytes(b ^ mask[i % 4] for i, b in enumerate(payload))
            if opcode == 0x8:
                raise EOFError("WebSocket 对端关闭")
            if opcode == 0x9:
                # Pong
                continue
            chunks.append(payload)
            if fin:
                return b"".join(chunks).decode("utf-8", errors="replace")

    def close(self):
        try:
            self.sock.close()
        except OSError:
            pass


class CDPClient:
    def __init__(self, ws_url):
        self.ws = MinimalWS(ws_url, timeout=20)
        self.seq = 0
        self.exceptions = []
        self.console_errors = []
        self.api_responses = {}

    def call(self, method, params=None):
        self.seq += 1
        req_id = self.seq
        self.ws.send_text(json.dumps({"id": req_id, "method": method, "params": params or {}}))
        while True:
            msg = json.loads(self.ws.recv_text())
            if msg.get("method") == "Runtime.exceptionThrown":
                self.exceptions.append(msg.get("params", {}))
                continue
            if msg.get("method") == "Runtime.consoleAPICalled":
                params_ev = msg.get("params", {})
                if params_ev.get("type") == "error":
                    self.console_errors.append(params_ev)
                continue
            if msg.get("method") == "Network.responseReceived":
                resp = msg.get("params", {}).get("response", {})
                url = resp.get("url", "")
                parsed = urllib.parse.urlparse(url)
                if parsed.path.startswith("/api/"):
                    self.api_responses[parsed.path] = resp.get("status", 0)
                continue
            if msg.get("id") == req_id:
                if "error" in msg:
                    raise RuntimeError(f"CDP {method} 失败: {msg['error']}")
                return msg.get("result", {})

    def evaluate(self, expr):
        res = self.call("Runtime.evaluate", {"expression": expr, "returnByValue": True, "awaitPromise": True})
        if "exceptionDetails" in res:
            raise RuntimeError(f"JS 执行异常: {res['exceptionDetails']}")
        return res.get("result", {}).get("value")

    def wait_for(self, expr, timeout=20.0):
        deadline = time.time() + timeout
        last = None
        while time.time() < deadline:
            last = self.evaluate(expr)
            if last:
                return last
            time.sleep(0.15)
        raise TimeoutError(f"等待条件超时: {expr} (最后值={last!r}, exceptions={self.exceptions}, console_errors={self.console_errors})")

    def close(self):
        self.ws.close()


def run_browser_test(binary_path):
    chrome_bin = find_chrome()
    env = {k: v for k, v in os.environ.items() if not k.startswith("OCS_")}
    with tempfile.TemporaryDirectory(prefix="ocs-wasm-browser-") as tmp:
        root = Path(tmp)
        data_dir = root / "data"
        profile_dir = root / "profile"
        data_dir.mkdir()
        profile_dir.mkdir()

        with socket.socket() as s:
            s.bind(("127.0.0.1", 0))
            port = s.getsockname()[1]
        base = f"http://127.0.0.1:{port}"
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))

        log_path = root / "server.log"
        with log_path.open("w+") as srv_log:
            server = subprocess.Popen(
                [str(binary_path), "-data-dir", str(data_dir), "-listen", f"127.0.0.1:{port}"],
                env=env, stdout=srv_log, stderr=srv_log,
            )
            chrome = None
            cdp = None
            try:
                for _ in range(100):
                    if server.poll() is not None:
                        srv_log.seek(0)
                        raise RuntimeError(f"服务端提前退出: {srv_log.read()}")
                    try:
                        with opener.open(base + "/api/dashboard", timeout=2) as r:
                            if r.status == 200:
                                break
                    except Exception:
                        time.sleep(0.1)
                else:
                    raise RuntimeError("服务端启动超时")

                chrome = subprocess.Popen(
                    [
                        chrome_bin,
                        "--headless=new",
                        "--no-sandbox",
                        "--disable-background-networking",
                        "--no-first-run",
                        "--no-default-browser-check",
                        "--use-gl=angle",
                        "--use-angle=swiftshader",
                        "--enable-unsafe-swiftshader",
                        "--remote-debugging-port=0",
                        f"--user-data-dir={profile_dir}",
                        "about:blank",
                    ],
                    stdout=subprocess.DEVNULL,
                    stderr=subprocess.DEVNULL,
                )

                debug_port = None
                port_file = profile_dir / "DevToolsActivePort"
                for _ in range(100):
                    if chrome.poll() is not None:
                        raise RuntimeError("Chrome 启动失败")
                    if port_file.exists():
                        lines = port_file.read_text().splitlines()
                        if lines and lines[0].strip().isdigit():
                            debug_port = int(lines[0].strip())
                            break
                    time.sleep(0.1)
                if not debug_port:
                    raise RuntimeError("等待 Chrome DevToolsActivePort 超时")

                with opener.open(f"http://127.0.0.1:{debug_port}/json/list", timeout=5) as r:
                    targets = json.loads(r.read())
                page_target = next(t for t in targets if t.get("type") == "page")
                cdp = CDPClient(page_target["webSocketDebuggerUrl"])
                cdp.call("Runtime.enable")
                cdp.call("Page.enable")
                cdp.call("Network.enable")
                cdp.call("Emulation.setDeviceMetricsOverride", {
                    "width": 1280, "height": 800, "deviceScaleFactor": 1, "mobile": False,
                })

                # 1. 访问首页（数据看板），验证 WASM 加载、Canvas 渲染、标题更新与真实 API 拉取
                cdp.call("Page.navigate", {"url": base + "/"})
                cdp.wait_for("""(() => {
                    const boot = document.getElementById('boot-status');
                    const canvas = document.querySelector('#mygo canvas');
                    return boot && boot.hidden && canvas && canvas.width > 0 && canvas.height > 0 && document.title.includes('数据看板');
                })()""", timeout=25.0)
                time.sleep(0.5)
                cdp.evaluate("1")
                assert cdp.api_responses.get("/api/dashboard") == 200, f"首页未成功请求 /api/dashboard: {cdp.api_responses}"
                assert cdp.api_responses.get("/api/config") == 200, f"首页未成功请求 /api/config: {cdp.api_responses}"
                print("  [PASS] 首页 / WASM 加载、Canvas 渲染与 /api/dashboard /api/config 闭环正常，标题:", cdp.evaluate("document.title"))

                # 2. 验证直达 /records 与 /settings 路由均能正常加载 WASM、同步标题并请求对应 API
                for route, expected_title, expected_api in [
                    ("/records", "题库记录", "/api/records"),
                    ("/settings", "系统设置", "/api/settings"),
                ]:
                    cdp.call("Page.navigate", {"url": base + route})
                    cdp.wait_for(f"""(() => {{
                        const canvas = document.querySelector('#mygo canvas');
                        return canvas && canvas.width > 0 && document.title.includes({json.dumps(expected_title)});
                    }})()""", timeout=25.0)
                    time.sleep(0.5)
                    cdp.evaluate("1")
                    assert cdp.api_responses.get(expected_api) == 200, f"路由 {route} 未成功请求 {expected_api}: {cdp.api_responses}"
                    print(f"  [PASS] 路由 {route} 渲染与 {expected_api} 闭环正常，标题:", cdp.evaluate("document.title"))

                # 3. 验证移动端 375x812 视口下不崩溃、Canvas 正常调整尺寸
                cdp.call("Emulation.setDeviceMetricsOverride", {
                    "width": 375, "height": 812, "deviceScaleFactor": 2, "mobile": True,
                })
                cdp.wait_for("""(() => {
                    const canvas = document.querySelector('#mygo canvas');
                    return canvas && canvas.clientWidth <= 375 && canvas.clientWidth >= 300;
                })()""", timeout=10.0)
                print("  [PASS] 移动端 375x812 视口自适应正常")

                assert not cdp.exceptions, f"页面存在未捕获异常: {cdp.exceptions}"
                assert not cdp.console_errors, f"页面存在控制台错误: {cdp.console_errors}"
                print("Chrome WASM 端到端闭环验证全部通过！")
            finally:
                if cdp:
                    cdp.close()
                if chrome and chrome.poll() is None:
                    chrome.terminate()
                    try:
                        chrome.wait(timeout=5)
                    except subprocess.TimeoutExpired:
                        chrome.kill()
                if server.poll() is None:
                    server.terminate()
                    try:
                        server.wait(timeout=10)
                    except subprocess.TimeoutExpired:
                        server.kill()


if __name__ == "__main__":
    if len(sys.argv) != 2:
        raise SystemExit("用法: python3 scripts/test-wasm-browser.py 单二进制路径")
    run_browser_test(Path(sys.argv[1]).resolve(strict=True))
