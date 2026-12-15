"""Start the packaged launcher outside the checkout and verify its embedded UI."""

import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import threading
import urllib.request


binary = Path(sys.argv[1]).resolve()
web = Path("cmd/gui/web").resolve()
with tempfile.TemporaryDirectory() as work:
    # No real player, game files, Microsoft account or external catalogs.
    env = dict(os.environ, HOME=work, LOCALAPPDATA=work, HTTPS_PROXY="http://127.0.0.1:1")
    folder = Path(work, "Craftmind", "NovaData", "instances", "Smoke")
    folder.mkdir(parents=True)
    (folder / "instance.json").write_text(json.dumps({
        "Name": "Smoke", "Status": "installed", "Loader": "fabric",
        "Version": "0.16.10", "MC": "1.21.1"
    }), encoding="utf-8")
    app = subprocess.Popen(
        [str(binary), "-no-browser"], cwd=work, env=env, stdout=subprocess.PIPE
    )
    timer = threading.Timer(60, app.kill)
    timer.start()
    try:
        banner = app.stdout.readline().decode().strip()
        match = re.fullmatch(r"CRAFTMIND nova (http://127\.0\.0\.1:\d+/)", banner)
        assert match, "No loopback server address from packaged executable"
        url = match.group(1)
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))

        def get(route):
            with opener.open(url + route, timeout=5) as response:
                return response.read()

        for name in ("index.html", "app.js", "app.css"):
            assert get("" if name == "index.html" else name) == (web / name).read_bytes(), name
        settings = json.loads(get("settings"))
        assert settings["Microsoft"] == "pending"
        assert not json.loads(get("status"))["Busy"]
        print("Verified packaged", binary.name, settings["Version"], "and all three web resources")
        if sys.platform == "linux":
            # Use Chrome on the hosted runner without a display or game runtime.
            dom = subprocess.check_output([
                "google-chrome", "--headless", "--no-first-run", "--disable-background-networking",
                "--user-data-dir=" + str(Path(work, "browser")), "--virtual-time-budget=5000",
                "--dump-dom", url
            ], timeout=35).decode()
            assert "v" + settings["Version"] in dom
            assert 'aria-label="Играть · Smoke"' in dom
            assert 'aria-label="Проверить · Smoke"' in dom
            print("Chrome rendered the installed-instance controls")
        request = urllib.request.Request(url + "quit", data=b"{}", headers={
            "Content-Type": "application/json", "X-Nova-Request": "1", "Origin": url[:-1]
        })
        with opener.open(request, timeout=5) as response:
            assert json.load(response) is True
        assert app.wait(timeout=10) == 0
        print("Clean launcher shutdown verified")
    finally:
        timer.cancel()
        if app.poll() is None:
            app.kill()
            app.wait()
