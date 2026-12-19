"""Build an x64 GUI executable and a per-user NSIS installer on Windows or Linux."""
import hashlib
import os
from pathlib import Path
import re
import subprocess
import shutil

os.chdir(Path(__file__).resolve().parent)
out = Path("../release")
out.mkdir(exist_ok=True)
raw_version = os.environ.get("VERSION") or re.search(r'const version = "([0-9.]+)"', Path("model.go").read_text(encoding="utf-8")).group(1)
version = re.match(r"\d+\.\d+\.\d+", raw_version).group(0)
tags = "desktop,production"
target = dict(os.environ, GOOS="windows", GOARCH="amd64", CGO_ENABLED="0")


def run(*args, env=None):
    subprocess.run(args, check=True, env=env)


def go(*args):
    return subprocess.check_output(["go", *args], env=target, text=True).strip()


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
