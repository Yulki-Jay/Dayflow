"""Build an x64 GUI executable and a per-user NSIS installer on Windows or Linux."""
import hashlib
import os
from pathlib import Path
import re
import subprocess
import shutil
import tempfile
import urllib.request
import zipfile

os.chdir(Path(__file__).resolve().parent)
out = Path("../release")
out.mkdir(exist_ok=True)
raw_version = os.environ.get("VERSION") or re.search(r'const version = "([0-9.]+)"', Path("model.go").read_text(encoding="utf-8")).group(1)
version = re.match(r"\d+\.\d+\.\d+", raw_version).group(0)
tags = "desktop,production"
target = dict(os.environ, GOOS="windows", GOARCH="amd64", CGO_ENABLED="0")

CACHE = Path(os.environ.get("DAYFLOW_DEP_CACHE", ".dayflow-cache"))
CACHE.mkdir(parents=True, exist_ok=True)
FFMPEG_URL = os.environ.get("FFMPEG_URL", "https://www.gyan.dev/ffmpeg/builds/ffmpeg-release-essentials.zip")
WEBVIEW2_URL = os.environ.get("WEBVIEW2_URL", "https://go.microsoft.com/fwlink/?linkid=2124701")

def download(url, destination):
    if destination.exists() and destination.stat().st_size > 1024:
        return destination
    print(f"Downloading {url}")
    tmp = destination.with_suffix(destination.suffix + ".part")
    with urllib.request.urlopen(url, timeout=180) as source, tmp.open("wb") as target:
        shutil.copyfileobj(source, target)
    tmp.replace(destination)
    return destination

def prepare_ffmpeg():
    tools = out / "tools"
    tools.mkdir(parents=True, exist_ok=True)
    target = tools / "ffmpeg.exe"
    if target.exists():
        return target
    archive = download(FFMPEG_URL, CACHE / "ffmpeg-windows.zip")
    with zipfile.ZipFile(archive) as zf:
        candidate = next((n for n in zf.namelist() if n.lower().endswith("/bin/ffmpeg.exe")), None)
        if not candidate:
            raise RuntimeError("FFmpeg archive does not contain bin/ffmpeg.exe")
        with zf.open(candidate) as src, target.open("wb") as dst:
            shutil.copyfileobj(src, dst)
    return target

def prepare_webview2():
    target = out / "WebView2RuntimeInstallerX64.exe"
    if target.exists():
        return target
    return download(WEBVIEW2_URL, target)

def prepare_flow_resources(ffmpeg):
    source = Path("../Dayflow/Dayflow/Videos")
    converter = ffmpeg
    if os.name != "nt":
        converter = os.environ.get("FFMPEG_CONVERTER") or shutil.which("ffmpeg")
        if not converter:
            raise RuntimeError("A host FFmpeg is required to convert bundled Flow resources on Linux")
    destination = Path("ui/flow")
    destination.mkdir(parents=True, exist_ok=True)
    for old in destination.glob("*.mp4"):
        old.unlink()
    for mov in sorted(source.glob("flow_*.mov")):
        target = destination / (mov.stem + ".mp4")
        command = [str(converter), "-y", "-v", "error", "-i", str(mov), "-c:v", "libx264", "-preset", "veryfast", "-crf", "26", "-an", str(target)]
        run(*command)
    return destination


def run(*args, env=None):
    subprocess.run(args, check=True, env=env)


def go(*args):
    return subprocess.check_output(["go", *args], env=target, text=True).strip()

ffmpeg = prepare_ffmpeg()
prepare_webview2()
prepare_flow_resources(ffmpeg)
run("go", "test", "./...")
run("go", "vet", "-tags", tags, "./...", env=target)
run("go", "run", "github.com/tc-hib/go-winres@v0.3.3", "simply", "--arch", "amd64",
    "--icon", "dayflow.ico", "--manifest", "gui", "--product-name", "Dayflow",
    "--file-description", "Dayflow for Windows", "--product-version", version,
    "--file-version", version)
run("go", "build", "-trimpath", "-tags", tags, "-ldflags=-s -w -H windowsgui",
    "-o", out / "Dayflow.exe", ".", env=target)

modules = go("list", "-tags", tags, "-deps", "-f",
             "{{if .Module}}{{if not .Module.Main}}{{.Module.Path}} {{.Module.Dir}}{{end}}{{end}}", ".")
with (out / "THIRD-PARTY-NOTICES.txt").open("w", encoding="utf-8") as notices:
    for module in ["Go " + go("env", "GOROOT"), *sorted(set(modules.splitlines()))]:
        name, root = module.split(" ", 1)
        files = sorted(Path(root).glob("LICENSE*"))
        if name.endswith("go-webview2"):
            files.append(Path(root) / "webviewloader/LICENSE")
        if not files:
            raise RuntimeError("Missing license for " + name)
        for file in files:
            if file.is_file():
                notices.write(f"\n\n{name} ({file.name})\n\n")
                notices.write(file.read_text(encoding="utf-8"))
    notices.write("\n\nBundled FFmpeg\n\nSource: https://www.gyan.dev/ffmpeg/builds/\nThe installed binary is distributed with its accompanying FFmpeg license and build metadata.\n")
    notices.write("\n\nMicrosoft WebView2 Runtime\n\nSource: https://developer.microsoft.com/microsoft-edge/webview2/\nThe Evergreen Standalone Runtime installer is redistributed as part of the Dayflow Windows installer.\n")

nsis = os.environ.get("MAKENSIS") or shutil.which("makensis")
if not nsis:
    nsis = r"C:\Program Files (x86)\NSIS\makensis.exe"
prefix = "/" if os.name == "nt" else "-"
compiler = subprocess.check_output([nsis, prefix + "VERSION"], text=True)
v = re.search(r"(\d+)\.(\d+)", compiler)
if not v or tuple(map(int, v.groups())) < (3, 11):
    raise RuntimeError("Use NSIS 3.11+ with working PE relocation handling")
run(nsis, prefix + "DVERSION=" + version, "installer.nsi")
setup = out / f"Dayflow-{version}-windows-x64-setup.exe"
digest = hashlib.sha256(setup.read_bytes()).hexdigest()
setup.with_suffix(".exe.sha256").write_text(f"{digest}  {setup.name}\n", encoding="ascii")
print(setup, digest)
