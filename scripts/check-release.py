"""在空目录中检查单个发布文件能否独立提供内置 WASM 网页与题库 API。"""

import gzip
import json
import os
from pathlib import Path
import shutil
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request


def check_release(binary, version):
    environment = {key: value for key, value in os.environ.items() if not key.startswith("OCS_")}
    with tempfile.TemporaryDirectory(prefix="ocs-release-check-") as directory:
        runtime = Path(directory)
        executable = runtime / binary.name
        shutil.copy2(binary, executable)
        executable.chmod(executable.stat().st_mode | 0o100)
        result = subprocess.run(
            [str(executable), "-version"], cwd=runtime, env=environment,
            capture_output=True, text=True, check=True, timeout=10,
        )
        assert result.stdout.strip() == f"OCS-Tiku {version}", result.stdout
        assert not result.stderr.strip(), result.stderr
        assert list(runtime.iterdir()) == [executable], "查询版本不应创建运行文件"

        with socket.socket() as listener:
            listener.bind(("127.0.0.1", 0))
            port = listener.getsockname()[1]
        base = f"http://127.0.0.1:{port}"
        # 本地检查直接连接回环地址，避免维护环境代理影响结果。
        client = urllib.request.build_opener(urllib.request.ProxyHandler({}))

        def fetch(route, headers=None):
            req = urllib.request.Request(base + route, headers=headers or {})
            with client.open(req, timeout=10) as response:
                assert response.status == 200, (route, response.status)
                return response.read(), response.headers

        with (runtime / "startup.log").open("w+") as log:
            process = subprocess.Popen(
                [str(executable), "-listen", f"127.0.0.1:{port}"],
                cwd=runtime, env=environment, stdout=log, stderr=log,
            )
            try:
                for _ in range(100):
                    if process.poll() is not None:
                        log.seek(0)
                        raise AssertionError(f"服务启动失败：{log.read()}")
                    try:
                        index, _ = fetch("/")
                        break
                    except (urllib.error.URLError, TimeoutError):
                        time.sleep(0.1)
                else:
                    raise AssertionError("服务启动超时")

                assert b'id="mygo"' in index, "首页缺少 MyGo 挂载容器"
                assert b"/wasm_exec.js" in index, "首页缺少 wasm_exec.js 引用"
                assert b"/app.wasm" in index, "首页缺少 app.wasm 引用"

                wasm_exec, js_headers = fetch("/wasm_exec.js")
                assert len(wasm_exec) > 1000, "wasm_exec.js 内容异常"
                assert "javascript" in js_headers.get("Content-Type", "").lower(), js_headers.get("Content-Type")

                wasm_gz, gz_headers = fetch("/app.wasm", headers={"Accept-Encoding": "gzip"})
                assert gz_headers.get("Content-Type") == "application/wasm", gz_headers.get("Content-Type")
                assert gz_headers.get("Content-Encoding") == "gzip", gz_headers.get("Content-Encoding")
                raw_wasm = gzip.decompress(wasm_gz)
                assert raw_wasm[:4] == b"\x00asm", "gzip 解压后不是有效的 WASM 模块"

                wasm_plain, plain_headers = fetch("/app.wasm", headers={"Accept-Encoding": "identity"})
                assert plain_headers.get("Content-Type") == "application/wasm", plain_headers.get("Content-Type")
                assert not plain_headers.get("Content-Encoding"), plain_headers.get("Content-Encoding")
                assert wasm_plain[:4] == b"\x00asm", "非压缩回退不是有效的 WASM 模块"

                for route in ("/records", "/settings"):
                    page, _ = fetch(route)
                    assert page == index, f"页面路由异常：{route}"

                config_raw, _ = fetch("/api/config")
                config = json.loads(config_raw)
                assert config and config[0]["method"] == "post", "题库配置应使用 POST 搜索"
                fields = config[0]["data"]
                assert "images" in fields["images"]["handler"], "题库配置缺少图片数组解析器"
                for field in ("suggestion_title", "suggestion_options"):
                    assert fields[field] == "${" + field + "}", f"题库配置缺少图片优化字段：{field}"

                for method in ("HEAD", "GET"):
                    request = urllib.request.Request(config[0]["url"] + "?t=1", method=method)
                    with client.open(request, timeout=5) as response:
                        assert response.status == 200, (method, response.status)
                        body = response.read()
                        if method == "HEAD":
                            assert not body, "HEAD 探测不应返回正文"
                        else:
                            assert json.loads(body)["ok"], "题库连接探测失败"

                dashboard_raw, _ = fetch("/api/dashboard")
                dashboard = json.loads(dashboard_raw)
                assert dashboard["stats"]["total"] == 0, "连接探测不应产生答题记录"
                assert (runtime / "config.yaml").is_file(), "未生成配置文件"
                assert (runtime / "ocs-tiku.db").is_file(), "未生成数据库"
                assert not (runtime / "frontend").exists(), "运行不应依赖外部网页目录"

                for route in ("/missing.js", "/assets/missing.js", "/api/missing"):
                    try:
                        fetch(route)
                    except urllib.error.HTTPError as error:
                        assert error.code == 404, (route, error.code)
                    else:
                        raise AssertionError(f"缺失资源未返回 404：{route}")
            finally:
                process.terminate()
                try:
                    process.wait(timeout=10)
                except subprocess.TimeoutExpired:
                    process.kill()
                    process.wait(timeout=10)
        print(f"单文件启动检查通过：{binary.name}")


if __name__ == "__main__":
    if len(sys.argv) != 3:
        raise SystemExit("用法: python3 scripts/check-release.py 可执行文件 版本号")
    check_release(Path(sys.argv[1]).resolve(strict=True), sys.argv[2])
