# Dayflow for Windows

Windows 10/11 x64 桌面端，当前版本 0.1.0。程序使用系统 WebView2、Win32、SQLite 和 Go，界面资源随 EXE 分发。无需 Python 或 Node.js 运行环境。

## 安装与使用

1. 从本地构建输出目录 `release/` 打开 `Dayflow-0.1.0-windows-x64-setup.exe`。安装程序尚未做 Authenticode 签名，请先确认来源，用 `Get-FileHash .\Dayflow-0.1.0-windows-x64-setup.exe -Algorithm SHA256` 与同目录的校验文件比对。安装目录为当前用户的 `%LOCALAPPDATA%\Programs\Dayflow`。缺少 [WebView2 Evergreen Runtime](https://developer.microsoft.com/microsoft-edge/webview2/) 时，启动程序会请求安装。
2. 首次打开可选择暂不录制。开启后切到其他应用，默认每 10 秒采样前台窗口所在的整块显示器。Dayflow 自身和命中排除关键词的前台窗口会跳过。后台可见的敏感窗口也可能入镜，处理密码等信息前请暂停。应用不会录音。
3. 回到时间线点击“立即分析”，或等待约 15 分钟。点击卡片查看时间、摘要和画面。拖动进度条、播放或点击画面全屏。左右方向键切换日期，Ctrl+F 搜索当天，周视图可跳转到某个活动。只有本机卡片可以修改和删除。
4. 日报可填入昨日活动，编辑后自动保存。周报展示工作流、分类、应用占比和相邻活动的切换。不同设备并行时分别累计。离线问答提供关键词检索。专注页提供目标倒计时和结束提醒。在设置里可导出一年内任意区间的时间线 Markdown。
5. 关闭主窗口会留在托盘。左键打开，右键可开始、暂停、定时暂停、分析或退出。手动开关跨重启保留。定时暂停时退出，下次启动仍停止。升级、卸载前请从托盘退出。

### 本地数据与模型

- 数据库和 WebView2 用户目录位于 `%LOCALAPPDATA%\Dayflow`。卸载保留日志。完全删除前请先退出并备份整个目录。勿在多台机器间复制正在使用的数据库。
- 截图默认保留不超过 7 天、目标容量 2048 MB，大约每两分钟清理。设置里的占用指 JPEG 总量，SQLite 文件还会保留可复用页。卡片、日报、问答和同步缓存独立保存。清理截图会影响回放和重新分析。应用凭据和设置使用当前用户 DPAPI 加密，截图、标题、摘要和缓存未单独加密。
- 离线模式按应用、标题和空闲时长整理卡片，可设置每个分类的本地关键词。模型开关默认关闭。Ollama 可填 `http://127.0.0.1:11434/v1`，LM Studio 可填 `http://127.0.0.1:1234/v1`。填写实际已安装并运行的模型 ID。支持 HTTPS OpenAI 兼容接口及完整的 `/chat/completions` 地址。
- 启用模型后，分析会发送窗口标题、时间和分类说明。视觉开关额外发送最多 12 帧，需支持图片输入。日报和问答会发送日期范围内所有设备的卡片摘要，问答还包括最近三轮对话。测试按钮仅验证文本连接。模型失败会保留本地卡片，近期任务在相同服务、模型和视觉策略下最多自动重试三次。手工编辑后停止自动回填。

### WebDAV

- 两端使用相同的服务器、共享目录和快照文件名。使用 HTTPS 和独立私密账户，服务器应支持 Basic Auth、PROPFIND、MKCOL、GET、PUT、强 ETag 和条件写入。不跟随重定向。手动同步也会发布本机所有留存日期。自动同步在启动时及每 15 分钟执行。
- 兼容原有 Mac 的 `Dayflow/YYYY-MM-DD/timeline.json`。Windows 独立写入 `Dayflow/devices/<UUID>/YYYY-MM-DD/timeline.json`。在 Windows 的“远程文件夹”中填共享根目录，例如 `Dayflow`。日期以源设备的凌晨四点为界。
- 一个旧目录只允许一台 Mac 继续写入。其他 Mac 先在设置的 WebDAV 区域展开 **Multiple devices**，选 **Use this Mac’s device directory** 并保存。Windows 自动发现并缓存其他设备。Mac 可输入 Windows 设置里的设备 UUID 和日期，点 **Load read-only snapshot** 查看活动与站会。旧版 Mac 需要更新源码后重新构建才有此入口。
- 采用按来源汇总的只读副本，各设备只改自己的记录。Windows 检测到外部改写会停止覆盖，请先保留远端和本地副本再核对目录、设备 ID 和服务器 ETag。换一个共享文件夹可创建独立归档。删除远端文件不会自动清除已缓存副本，可在设置里清除同步缓存。
- 截图上传默认关闭。开启后上传仍可用的 JPEG 和缩略图。远端画面按需读取并校验 SHA-256。单个远程文件读取上限 32 MiB，macOS HEVC 回放取决于系统解码能力。文本备份也可能包含窗口标题。远端无端到端加密，已上传的媒体不会随本机删除。详见[同步协议](../Dayflow/docs/webdav-timeline-sync.md)。

## 构建与验证

使用 Go 1.26.6、Python 3.10+ 和 NSIS 3.11+。需联网下载已锁定的 Go 模块和 go-winres。在仓库根目录执行以下命令。

```sh
cd windows
go mod verify
go test ./...
python package.py
```

Linux 使用 `python3 package.py`。脚本先测试、执行 Windows vet，生成图标与 GUI 清单，交叉编译并打包，输出到仓库根目录的 `release/`。应用图标和导航资源来自本仓库的 Assets.xcassets。安装目录包含 MIT 许可及依赖声明。开发和参考来源见[工程记录](../docs/engineering/windows.md)。

可选浏览器测试需要 Node.js、playwright-core 和 Chromium。测试通过标准管道调用临时数据库，使用合成画面，不启动真实采集。

```sh
npm install --prefix /tmp/dayflow-ui --no-save playwright-core@1.66.1
NODE_PATH=/tmp/dayflow-ui/node_modules DAYFLOW_BROWSER=/path/to/chromium go test -count=1 -run TestBrowser
go test -race ./...
```

Windows 测试默认验证 DPAPI 往返。只有在专用、无私人内容的隔离桌面且记事本已置于前台时，才可设置 `DAYFLOW_ISOLATED_NOTEPAD=1` 验证单帧采集和排除。GitHub Actions 的 Windows 工作流可手动运行，构建后检查安装、主窗口和卸载，不上传用户数据。

## 当前范围

这是首个可安装版本。尚未验证真实 Windows 10/11 上的完整 WebView2、托盘、多屏 DPI、睡眠唤醒和开机启动流程。Windows 采用 JPEG 采样，未提供原版 HEVC 编码、完整 Flow 分心代理、Privacy Shield 识别遮罩、Agents 集成或各云厂商专用 CLI。Mac 端按需查看其他设备，尚不在主时间线上合并显示。

### 0.1.0 功能补充

- 时间线分析会保留最近 45 分钟的只读上下文，并可在一个采样批次中生成多个连续活动卡片。跨午夜卡片仍按凌晨 4 点的源设备日保存。
- “专注”页提供多目标、暂停恢复、逐分钟智能检查、分心提醒退避和会话历史。时间线支持每日专注目标、局部区间评分、连续回顾和目标进度。
- “问答”支持多个本地会话、重命名、删除、取消模型请求、日期引用跳转和时间分布图。“代理”页支持 MCP 权限和 Claude Code / Codex 会话回顾。读取本机代理记录不会自动上传，模型总结前会单独确认。
- 设置支持 Gemini 原生接口、OpenAI 兼容接口、Ollama、LM Studio、Codex CLI、Claude Code CLI、补充摘要要求、深色模式、应用图标、FFmpeg HEVC 压缩和 H.264 延时视频导出。
- Windows 隐私设置支持隐私浏览窗口跳过、敏感网站域名过滤、本机 OCR 敏感文字遮挡以及额外关键词。OCR、浏览器地址和遮挡都在截图保存前执行，识别失败会丢弃该帧。


### 自包含 Windows 安装包

从 `v0.1.5-windows-macos` 开始，Windows 安装程序会把以下组件一并打包到安装包中。

- Microsoft WebView2 Evergreen Standalone x64 安装程序。安装 Dayflow 时静默安装，之后由系统 WebView2 运行时供 Wails 使用。
- FFmpeg Windows x64 可执行文件，安装到 Dayflow 的 `tools` 目录。HEVC 压缩、H.264 延时视频和媒体解码优先使用该版本。
- 官方 Flow 视频资源。构建时从 macOS 工程转换成 WebView2 兼容的 MP4，并嵌入 Windows 应用。

因此自包含安装包会显著大于早期约 5 MB 的轻量包，预计约 300 MB 以上。旧版依赖系统 WebView2 和 PATH 中的 FFmpeg。
