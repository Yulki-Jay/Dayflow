# Dayflow Windows 开发记录

## 基线与设计

- 本仓库 0576d64 基于 2.6.0。以 Core/Sync/WebDAVTimelineSync.swift、WebDAVMediaSync.swift、DailyRecapModels.swift 和每日备份测试为互操作依据。原版按本地 04:00 分日，源设备决定 day，Keychain 保存密码，单向 PUT 全量替换同一天。
- 官方 JerryZLiu/Dayflow 343fe6b（2.9.11，MIT）为产品基线。对照 ScreenRecorder、RecordingPreferences、AnalysisManager、IdleBatchClassifier、LLMTypes、OpenAICompatibleProvider、WeeklyDashboardBuilder 和 MainView。默认 10 秒采样，15 分钟分析，超过两分钟的中断切段，空闲不调用模型。周一开周，日历日与时间线日分开。
- 社区 SeiShonagon520/Dayflow ac6d3e0（CC BY-NC-SA 4.0）仅调研 Win32 前台识别、敏感窗口过滤、后台任务恢复和托盘生命周期。不引入该项目代码、文案或资源。
- windows/ 独立 Go 模块，Wails 使用系统 WebView2，静态界面随 exe 嵌入，无需常驻 Python 服务。SQLite 存记录，凭据由当前用户 DPAPI 保护。默认全离线，录制、模型、媒体上传分别授权。原始素材用 v1 已支持的 JPEG，避免对 HEVC 编码器的依赖。
- 界面复用仓库图标。左侧窄导航，顶部日期、筛选，中央时间线，右侧活动详情和可拖动回放。参考官方暖白 #fffdf8、杏色 #ffdfc6、橙 #ec692d、墨色 #332a26、灰褐 #82746a。衬线标题与 Segoe UI / 微软雅黑正文。日报以工作流格子和站会为主，周报提供应用与分类分布。
- shared/webdav/ 维护跨语言契约样本。保留 macOS 原路径，每台 Windows 使用 devices/<UUID>/YYYY-MM-DD/timeline.json。来源与活动 ID 联合标识，只允许修改本机记录，其他设备作为只读副本。用条件写保护同路径竞争，不向远端传播物理清理。

## 验证路线

1. 本地数据、分日、批处理、重启恢复和模型异常走 Go 测试。
2. 使用临时 DAV 服务验证两端样本、重试、冲突、媒体与隐私。
3. 在 Chromium 检查主要页面与操作，单独交叉编译 Win32 代码。
4. 用 NSIS 打包并检查产物，Windows 原生与 macOS 原生验证分别记录。

### 存储阶段

Go 测试通过。覆盖 Swift 契约样本、凌晨边界、禁止不安全的远端地址、敏感窗口、批次事务回滚、编辑与清理后摘要保留。

### 模型与同步阶段

已用 httptest 验证视觉 chat/completions、断网回退、空闲判定、双 Windows 节点及 macOS 格式快照共存、ETag、媒体保留及校验、鉴权停止与临时错误重试。未连接用户的真实服务器。

### 桌面服务阶段

完成 Win32 活动屏幕采集、空闲检测、前台排除、DPAPI 和启动项接口。Windows amd64 编译与 vet 通过，Linux 下用测试替身验证设置重启、跨服务凭据隔离、只读设备检索和聊天历史。

### 跨端联调

- Chromium + Playwright 经标准输入输出调用 Go 服务，使用临时 SQLite 数据库。首次运行发现全局导航函数覆盖 Wails 的 window.go，改名后重新跑通六个页面，核对 1210×780 和 850×580 截图。测试桥仅在 go test 存在。
- macOS 保留旧路径，增加独立设备目录和按 UUID、日期只读加载。Linux Swift 6.1.2 通过改动文件的语法解析，抽取原有 Foundation 数据结构编译解码两份样本，含 Go 生成的 windows-v1.json。SwiftUI、GRDB、Keychain 与 Xcode XCTest 尚未在 macOS 验证。

### 安装与 Win32 验证

- 首轮 Ubuntu NSIS 3.08 生成的安装程序在 Wine 发生页错误，检查发现 PE 重定位表异常。切换至 NSIS 3.11 后重新构建，安装、逐字节对比安装后的 Dayflow.exe、卸载及校验和全部通过，构建脚本限制最低版本。
- 在独立 Wine 12.0-rc2 + Xvfb 桌面以 Windows 测试二进制运行 13 项测试，含 Notepad 前台捕获、JPEG 解码、应用排除和 DPAPI 往返。Playwright 在 Linux 独立执行。Wine 不代表真实 Windows，原生 CI 另含安装、窗口标题和卸载检查。

### 0.1.0 交付复核

- 加入应用切换关系图、分类流向图、日报自动保存、离线切段与分类规则。失败批次落库，自动回填限最近 24 小时、每分钟最多一条、每条三次。更换模型服务或视觉策略隔离重试队列，编辑和删除撤销回填。
- Windows 发送快照前保存待写内容摘要，用于识别 PUT 后进程中断。设备 ID、内容摘要、强 ETag 和条件请求共同限制更新。首次发布使用 If-None-Match。既有媒体默认保留。
- 最终 Linux 下 Go 模块校验、单元测试、竞态检测、Windows vet 和 Playwright 通过。普通 Go 测试覆盖率 67.1%，不含 Windows 专属文件与可选浏览器测试。Windows 测试 EXE 在隔离 Wine 桌面通过 18 项，可选浏览器测试独立运行。最终安装包经 Wine 静默安装、文件比对、卸载和 SHA-256 校验。Windows GitHub Actions 未运行。
- 待实机复核 Windows 首启及 WebView2 自动安装，窗口缩放、锁屏、托盘、长时间录制、开机启动、真实模型和 DAV 服务，以及 macOS 全量构建与双机同步。详见 [Windows 说明](../../windows/README.md)。

## 官方 2.9.11 对齐记录

2026-12-19 再次核对 JerryZLiu/Dayflow 的 HEAD 为 343fe6b。Windows 0.1.0 的倒计时、单卡片和 OpenAI 接口不覆盖所有原版路径。以下分别记录已落地行为、验证和仍需核对部分。

| 官方依据 | Windows 实现与验证 | 差异或外部条件 |
| --- | --- | --- |
| FlowDistractionAgent、FlowAgentSettings | 逐分钟取有效样本，目标勾选，暂停恢复，分心切换和提醒退避，三次检查错误停用。模拟模型及浏览器回归通过 | 使用系统消息提醒，未移植桌面角色动画、官方托管会话 |
| StorageManager+DayGoals、TimelineReview | 分类目标、跳过、专注/中性/分心、局部覆盖及清除、连续回顾。区间和交互测试通过 | 目标及评分保存在本机 |
| dayflow-cli/MCPServer.swift | 实现八项查询和六项编辑工具，首选项单独授权，按当前 SID 限制本机命名管道。JSON-RPC 分发和撤销测试通过 | 客户端使用设置中的配置连接，需要运行桌面端 |
| GeminiDirectProvider、ChatCLIProcessRunner | Gemini 原生接口、Codex 和 Claude 非交互会话、图文输入、生成提示词。模拟 HTTP 及 CLI 测试通过 | 使用各自账户，未调用真实服务，无 CLI 自动更新 |
| RecordingPrivacy、SiteCategoryCatalog、PrivacyShield | 复制上游 MIT 域名清单至 sites.json。Windows UI Automation 读取前台浏览器主机名，Windows OCR 按行遮挡，失败丢帧。规则、像素、域名和脚本语法测试通过 | 使用本地规则，未使用官方订阅模型。WinRT 与具体浏览器需 Windows 实测 |
| FrameStore、Timelapse | 最高 720/1080 像素高，分段 MP4，最后一帧验证后事务替换 JPEG，H.264 延时导出及 WebDAV 帧清单。真实 FFmpeg 六帧解码和模拟上传通过 | 可选 FFmpeg，按已分析卡片切段，最长 600 秒或 120 帧，仍支持 JPEG |

### 0.1.0 后续对齐阶段

- 连续时间线分析改为输出 `cards` 数组，带 45 分钟只读上下文，校验卡片边界连续、无重叠后单事务写入。跨凌晨测试覆盖时间标签和数据日。
- 补齐每日目标、时间线区间评分、专注历史、代理 MCP、代理会话回顾、多会话问答、晨间简报、深色模式、应用图标、FFmpeg HEVC/H.264 和敏感信息预处理。
- 最终回归使用 Go race、Windows vet、Playwright 浏览器测试、隔离 Wine 的原生采集测试。`release/Dayflow-0.1.0-windows-x64-setup.exe` 重新生成，大小约 5.3 MB，SHA-256 已验证。复用已初始化的 Wine 前缀完成静默安装、安装文件比对和卸载。
- 新增 `MAKENSIS` 环境变量用于 Linux 或自定义 NSIS 路径。CI Windows 仍使用 NSIS 3.11+。


### 发布流程

`.github/workflows/release-cross-platform.yml` 在 `v*-windows-macos` 标签上同时构建 Windows x64 NSIS 安装包和 macOS Release `.app`。macOS CI 使用无签名构建，因为仓库当前没有可用的 Apple Developer 证书或 notarization 凭据。要得到可直接分发的 macOS DMG，需要在带证书的 macOS 环境执行 `scripts/release_dmg.sh`。
