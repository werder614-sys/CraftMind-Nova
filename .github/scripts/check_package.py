"""Verify the shipped Wails executable independently of the test binary."""

import ctypes as c
import os
from pathlib import Path
import struct
import subprocess
import sys
import tempfile
import time


def verify(binary):
    data = binary.read_bytes()
    if binary.suffix == ".exe":
        pe = struct.unpack_from("<I", data, 0x3C)[0]
        assert data[pe:pe+4] == b"PE\0\0"
        assert struct.unpack_from("<H", data, pe+4)[0] == 0x8664
        assert struct.unpack_from("<H", data, pe+24+68)[0] == 2  # Windows GUI
    else:
        assert data[:5] == b"\x7fELF\x02"
        assert struct.unpack_from("<H", data, 18)[0] == 62  # x86-64

    frontend = Path("cmd/gui/frontend")
    files = [f for f in frontend.rglob("*") if f.is_file()]
    assert files and all(f.read_bytes() in data for f in files), "incomplete desktop resources"
    assert b"NativeProbe.Finish" not in data, "test code in production"
    assert b"native-fixture-msa" not in data, "test account transport in production"
    modules = subprocess.check_output(["go", "version", "-m", binary], text=True)
    assert "github.com/wailsapp/wails/v2" in modules
    assert "-tags=desktop,production" in modules
    print(f"Verified architecture, Wails production tags and {len(files)} embedded files", flush=True)


def windows_window(pid):
    from ctypes import wintypes as w
    user = c.WinDLL("user32")
    user.FindWindowW.restype = w.HWND
    user.FindWindowW.argtypes = [w.LPCWSTR, w.LPCWSTR]
    user.GetWindowThreadProcessId.argtypes = [w.HWND, c.POINTER(w.DWORD)]
    user.IsWindowVisible.argtypes = [w.HWND]
    user.PostMessageW.argtypes = [w.HWND, w.UINT, w.WPARAM, w.LPARAM]
    hwnd = user.FindWindowW("CraftMindNova", "CRAFTMIND nova")
    owner = w.DWORD()
    if hwnd and user.IsWindowVisible(hwnd):
        user.GetWindowThreadProcessId(hwnd, c.byref(owner))
        if owner.value == pid:
            return lambda: user.PostMessageW(hwnd, 0x0010, 0, 0)  # WM_CLOSE


def close_linux(window):
    # Xvfb has no window manager. Send the same protocol as the title-bar X.
    x = c.CDLL("libX11.so.6")
    x.XOpenDisplay.restype = c.c_void_p
    d = c.c_void_p(x.XOpenDisplay(None))
    assert d
    x.XInternAtom.restype = c.c_ulong
    protocol = x.XInternAtom(d, b"WM_PROTOCOLS", 0)
    delete = x.XInternAtom(d, b"WM_DELETE_WINDOW", 0)

    class ClientMessage(c.Structure):
        _fields_ = [("type", c.c_int), ("serial", c.c_ulong), ("send", c.c_int),
                    ("display", c.c_void_p), ("window", c.c_ulong), ("message", c.c_ulong),
                    ("format", c.c_int), ("data", c.c_long*5)]

    class Event(c.Union):
        _fields_ = [("msg", ClientMessage), ("pad", c.c_long*24)]

    event = Event()
    event.msg = ClientMessage(33, 0, 1, d, window, protocol, 32, (c.c_long*5)(delete))
    ok = x.XSendEvent(d, c.c_ulong(window), 0, 0, c.byref(event))
    x.XSync(d, 0)
    x.XCloseDisplay(d)
    return ok


def linux_window(pid):
    result = subprocess.run(["xdotool", "search", "--onlyvisible", "--pid", str(pid),
                             "--all", "--name", "^CRAFTMIND nova$"], text=True, capture_output=True)
    if result.stdout.strip():
        window = int(result.stdout.splitlines()[0])
        return lambda: close_linux(window)


def no_listener(pid):
    if sys.platform == "win32":
        rows = subprocess.check_output(["netstat", "-ano"], text=True, errors="replace")
        for line in rows.splitlines():
            cols = line.split()
            assert not (len(cols) == 5 and cols[0] == "TCP" and
                        cols[3] == "LISTENING" and cols[4] == str(pid)), line
    else:
        rows = subprocess.check_output(["ss", "-Htlnp"], text=True)
        assert f"pid={pid}," not in rows, "launcher created a listening TCP socket"


def smoke(binary):
    find_window = windows_window if sys.platform == "win32" else linux_window
    with tempfile.TemporaryDirectory() as work:
        env = dict(os.environ, HOME=work, LOCALAPPDATA=work, HTTPS_PROXY="http://127.0.0.1:1")
        proc = subprocess.Popen([binary], cwd=work, env=env)
        try:
            deadline = time.monotonic() + 40
            while time.monotonic() < deadline:
                assert proc.poll() is None, f"launcher exited with {proc.returncode}"
                close = find_window(proc.pid)
                if close:
                    break
                time.sleep(0.2)
            else:
                raise RuntimeError("no visible native CRAFTMIND nova window")
            no_listener(proc.pid)
            assert close(), "could not send a native close request"
            assert proc.wait(timeout=15) == 0
            print("Visible packaged window, no launcher TCP listener, clean native close")
        finally:
            if proc.poll() is None:
                proc.kill()
                proc.wait()


if __name__ == "__main__":
    executable = Path(sys.argv[1]).resolve()
    verify(executable)
    if "--inspect-only" not in sys.argv:
        smoke(executable)
