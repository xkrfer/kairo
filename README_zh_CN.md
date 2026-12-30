<div align="center">
  <a href="https://github.com/xkrfer/kairo">
    <img src="assets/brand/logo.png" width="88" height="88" alt="Kairo">
  </a>

  <h1>Kairo</h1>

  <p>常驻 macOS 菜单栏的原生截图、文字识别与翻译工具。</p>

  <p><strong>简体中文</strong> · <a href="README.md">English</a></p>

  <p>
    <a href="packaging/Info.plist"><img src="https://img.shields.io/badge/macOS-26%2B-2563eb?style=flat-square" alt="macOS 26+"></a>
    <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/xkrfer/kairo?style=flat-square&amp;color=0ea5e9" alt="Go 版本"></a>
    <a href="https://github.com/xkrfer/kairo/actions/workflows/build-macos.yml"><img src="https://img.shields.io/github/actions/workflow/status/xkrfer/kairo/build-macos.yml?style=flat-square&amp;label=macOS%20build" alt="macOS 构建状态"></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0-10b981?style=flat-square" alt="GPL-3.0"></a>
  </p>

  <p>
    <a href="#功能特性">功能特性</a> ·
    <a href="#界面预览">界面预览</a> ·
    <a href="#下载安装">下载安装</a> ·
    <a href="#使用说明">使用说明</a> ·
    <a href="#从源码构建">源码构建</a> ·
    <a href="#开发指南">开发指南</a>
  </p>
</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="snapshots/zh-CN/translate-dark.png">
    <img src="snapshots/zh-CN/translate.png" width="92%" alt="Kairo 双栏翻译窗口，左侧为英语原文，右侧为中文译文">
  </picture>
</p>

## 功能特性

- **截图与标注。** 自动吸附窗口或拖动框选区域，添加箭头、可编辑文字和步骤编号，再复制、保存或贴到桌面。背景模板可统一设置边距、圆角和阴影。
- **滚动长截图。** 从页面中间开始，手动向上下或左右两端拼接，也可开启自动滚动。
- **选区录屏。** 可录系统声音和麦克风旁白，支持暂停、实时标注、剪辑、裁切和变速，成品可复制或保存为 MP4、GIF。
- **图片上传。** 一键复制标注后的图片并在后台上传到 S3 兼容存储，也可用 JavaScript 对接图床或自建接口。
- **悬浮贴图。** 把截图或剪贴板图片固定在其他窗口上方，随时缩放、旋转或调整透明度。
- **离线识别。** 使用 Apple Vision 在本机提取文字、二维码和条形码。可静默复制文字或连续追加识别结果。
- **翻译与朗读。** 支持截图翻译和划词翻译。原文与译文并排显示，可分别复制和朗读。查询单个英语单词时，会以词典形式展示释义和例句。
- **AI 动作。** 对文字执行解释、总结、润色等操作，也可以编写自己的提示词并绑定快捷键。

## 界面预览

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="snapshots/zh-CN/speech-dark.png">
    <img src="snapshots/zh-CN/speech.png" width="92%" alt="朗读偏好设置，展示 OpenAI 的服务地址、语音模型、音色和密钥输入框">
  </picture>
</p>
<p align="center"><sub>以 OpenAI 为例的朗读设置。预览图使用示例内容，随 GitHub 的浅色或深色主题切换。</sub></p>

## 下载安装

Kairo 需要 **macOS 26 Tahoe 或更高版本**。登录 GitHub，打开一次成功的 [macOS 构建](https://github.com/xkrfer/kairo/actions/workflows/build-macos.yml)，在 **Artifacts** 下下载 **Kairo-macos-adhoc**。解压下载的文件，再解压其中的 `Kairo.app.zip`，将 `Kairo.app` 移入「应用程序」。

构建产物使用本地临时签名。如下载已过期或需要针对本机架构编译，可以[从源码构建](#从源码构建)。

## 使用说明

启动后，点击菜单栏中的 Kairo 图标。在 **偏好设置 → 通用 → 权限** 中开启「屏幕录制」以使用截图功能。如需翻译其他应用里选中的文字，再开启「辅助功能」。

**登录时自动启动：** 从「应用程序」打开 Kairo，在 **偏好设置 → 通用** 开启「登录时自动启动」并点「保存」。点击「打开登录项…」可在 macOS 系统设置中查看或批准 Kairo。返回偏好设置时，开关会同步系统状态。

按 **⌥ 1** 框选区域，点击 **OCR** 提取文字，默认在本机识别。菜单栏的 **更多截图方式** 可直接复制、另存指针所在屏幕，或延时 3、5、10 秒再截图。倒计时期间可按 **Esc** 或从菜单取消。

**重截上次选区：** 「重截上次选区」会重新抓取相同位置并复制。显示器或缩放变化时重新框选；上次使用过模糊、马赛克或抹除时，先进入编辑器。重截不会重放上传或翻译。

**滚动长截图：** 标注前，选择 **更多工具 → 滚动长截图** 或「横向长截图」，沿选定方向缓慢来回滚动。Kairo 尝试只保留一次固定顶栏和底栏。自动滚动需辅助功能权限，只向下或向右滚动；画面静止、匹配不确定或目标窗口被遮挡时暂停。若内容重复，请回滚或将行号等特征纳入选区。最多拼接 200 帧，滚动方向最长 60,000 像素。点 **完成** 复制并贴图，或点 **先编辑** 裁剪、标注或遮盖。按 **Esc** 取消。

**检查接缝：** 拼入新画面后点「检查接缝」，暂停采集和自动滚动。橙色短线标出最近一次拼接的位置，箭头沿接缝移动预览。每次可增减 1 或 8 像素，在重叠区内最多调整 ±32 像素。正值保留更多内容，`0 px` 恢复自动结果。可直接完成或继续采集。若点「撤销上次拼接」，请先把页面滚回有重叠的位置再继续。自动滚动需重新开启。

**选区录屏：** 添加标注前选「更多工具 → 录制选区」，确认红框，可选显示指针和 3 秒倒计时。默认无声，可录系统声音（不含 Kairo 自身），也可开启点击高亮、单录麦克风或同时录两路声音。只有选了麦克风并点「开始录制」才会申请麦克风权限。暂停时停止采集，可继续录制或直接预览。实际录制合计最长 5 分钟。

**实时标注：** 开录前勾选。录制中用画笔、荧光笔、箭头、矩形、椭圆或聚光灯讲解。「步骤」点按放置序号，拖动可带箭头；「文字」在工具栏输入后点选画面放置。「3 秒渐隐」仅作用于之后画完的标记。选「操作桌面」可操作下方应用。撤销、重做和清空只改变后续画面。

**直接完成：** 录制中或暂停时，点「直接完成」可跳过剪辑，直接复制 MP4 / GIF。GIF 最长 30 秒。若录音缺轨、导出失败或复制期间剪贴板有新内容，会打开剪辑窗口供检查和重试。

**录屏剪辑：** 在缩略图时间轴上点选片段、拖动定位，按空格播放或暂停。`←` / `→` 逐帧移动，按住 `Shift` 每次移动一秒。可在播放头设定起止点，或在要删除的区间两端按 `S` 或 `⌘ B` 分割，点选中段后按 `⌫`。拖动选中片段两侧的白色手柄可缩短片段或找回两段之间删掉的画面，`Esc` 取消，松手后可一次撤销。

**贴出当前帧：** 点击「贴出当前帧」或按住 `⌥` 点「复制当前帧」，把播放头处裁切后的画面直接贴到桌面，不改剪贴板。可在贴图上继续选字、标注或保存，放弃录屏后贴图仍保留。

**裁切与导出：** 点「裁切画面」在完整原帧上拖出自由裁切框，也可选 16:9、4:3、1:1 或 9:16。拖动框内移动，拖角调整大小，回车应用，`Esc` 取消。「复制当前帧」复制裁切后的 PNG，保留剪辑窗口。预览和导出可选 0.5×、1×、1.5× 或 2×。声音随画面剪辑；MP4 会混合两路声音，勾选「静音」可移除音轨。GIF 无声，剪辑后和变速后的时长都不能超过 30 秒。最长边和帧率可选 640 px / 8 fps、960 px / 10 fps（默认）或 1280 px / 15 fps。复制成品可粘贴为文件；放弃或成功导出后清理临时原片。

**本机 OCR：** 长图会分段识别并按位置合并。「保留原行」恢复换行；「代码重识」关闭 Vision 词典纠错，按文字位置估算空格和缩进，以等宽字体显示，可随时恢复常规结果。规则表格可复制为 Markdown 或 TSV，缺失的单元格保留为空。重识和表格导出仅针对最近一次框选。模型 OCR 只返回文本。「批量识别（本机）」用 Vision 依次处理所选图片。

**对照原图与换引擎重识：** 点「对照原图」可并排核对最近一张图和正文，也可「贴出原图」。点「换引擎重识」可改用本机 Vision 或已配置的视觉模型，仅本次生效。选择「发送图片至…」才会把这张图发给对应服务。连续识别时只替换最后一段，识别失败或没有文字时保留已有正文。

**使用识别结果：** 结果窗显示行数和字数。拖选文字后，复制、朗读和「编辑后翻译」优先使用选中内容；没有选中时使用全文。翻译前可修改文字，确认后才会交给翻译服务。

**连续识别：** 在 OCR 结果窗开启「连续识别」，窗口会自动固定。点击「继续框选」并拖出下一块区域，松开鼠标后，新文字会追加到末尾。重复框选后点击复制即可一次复制全部文字。关闭开关后，下次识别会替换正文。**⌥ C** 只会静默复制，不会追加。拖动标题栏可移动窗口，拖动边缘或角落可调整大小。

**原图与暂存架：** 框选时用 `,` 和 `.` 回看整屏原图。菜单栏「更多截图方式」可浏览最近选区缩略图或清空历史，偏好设置的截图页可禁用历史。「加入暂存架」只保存截好的成图，勾选多张即可做本机批量 OCR、横竖拼接，或在「拼图预览」调整顺序、列数、间距、对齐和底色。两类图片均只存内存，各最多 10 张，共享默认 128 MiB 上限，优先保留暂存架。

**拼图编辑：** 点缩略图可旋转、翻转、还原或移除单张素材。「裁剪与标注」可在原窗口裁剪和标注，按 ⌘ S 应用到拼图，Esc 放弃本次修改。暂存架原图不变。可调外边距、单图圆角和 25%–200% 输出缩放；「编辑整张拼图」会合并素材后再打开编辑器。

**贴图右键菜单：**「裁剪与标注」从成图开始编辑；支持 OCR、翻译、AI 分析、保存、缩放旋转与透明度调整。

**导出：** 在输出设置填写文字水印，`{date}` 代表当天日期，留空关闭。复制、保存和上传使用带水印的成图，OCR、贴图与暂存架保留无水印版本。另存为支持 PNG、JPEG 和本机可编码时的 HEIC。

**访达与终端粘贴：** 在输出设置开启「适配访达与终端粘贴」后，新复制的截图可在访达粘贴为文件，在终端、iTerm2、Ghostty 等粘贴为路径，在其他应用仍是图片。请求文件或路径时才生成临时 PNG。剪贴板被替换后自动停止适配。临时 PNG 和通过复制生成的录屏成品存于私有临时目录，超过 24 小时后会在下次启动时清理。

**标注颜色：** 点击截图工具栏的颜色圆点，拖动取色盘、输入 HEX 色值，或用吸管从截图原图取色。点击面板外或按回车确认，按 Esc 取消。Kairo 在本次运行期间保留最近确认的 5 种颜色。

「更多工具」可临时隐藏水印或添加多个聚光灯。选中标注后按 ⌘ D 创建副本，或在画布内用 ⌘ C / ⌘ V 复制粘贴。截图、独立编辑器或贴图中按 ⌘ S 打开另存为。按住 ⌥ 可从贴图右上角拖出 PNG。输出设置可开启截图完成卡，方便继续编辑、贴图或在访达中定位文件。

**图片上传：** 在「偏好设置 → 输出与上传 → 图片上传」开启上传，选择 S3 或自定义 JavaScript 脚本，填写配置并保存。截图时点击云朵按钮「复制并上传」，即可粘贴图片。上传结果显示在当前屏幕顶部。普通复制不会上传。

**备份设置：** 在「偏好设置 → 通用 → 备份」勾选分组，点「导出」将已保存的设置写入 `.kairo` 文件。恢复时点「选取」，确认分组并检查设置，再点「保存」。备份不包含 API 密钥、自定义朗读脚本和图片上传配置。换机后需要重新填写密钥，并检查输出目录。

**贴图快捷键：** `F` 将贴图居中并适应当前屏幕，`O` 切换 55% 透明度对照，`R` 旋转，`H` 水平翻转，`E` 编辑，`T` 识别，`Y` 翻译，`⌘ S` 保存。

### 默认快捷键

| 快捷键 | 功能 |
| --- | --- |
| `⌥ 1` | 截图与标注 |
| `⌥ S` | 截图翻译 |
| `⌥ C` | 静默识别并复制文字 |
| `⌥ D` | 划词翻译 |
| `⌥ Q` | 使用视觉模型分析截图 |
| `⌥ 3` | 将剪贴板内容贴到桌面 |
| `⌥ H` | 隐藏或显示全部贴图 |
| `⌥ L` | 实时悬浮选源 |

**实时悬浮（Live Pin）** 以 GPU 零拷贝渲染将窗口、区域或显示器持续置顶刷新。同一来源的多个浮窗共享一条采集流；全部暂停即停流节能。不透明度仅作用于画面本身，状态胶囊与悬停工具栏保持清晰。「定格贴图」会把当前帧送入静态贴图流水线进行 OCR、翻译与标注。默认值可在 **偏好设置 → 贴图与悬浮 → 实时悬浮** 配置。受保护（DRM）内容可能显示黑屏，这是 macOS 系统限制。

- **自动排版位置**可选四个屏幕角落，默认为右上角。点击浮窗工具栏的「自动排版」后，可见且未锁定的浮窗会在当前浮窗所在屏幕排列。
- **默认显示 LIVE 标签**仅影响新建浮窗。工具栏的眼睛按钮可单独切换当前浮窗的标签。隐藏标签后，暂停、重连和来源关闭时仍会显示提示。
- **跳转源窗口**仅当能定位源窗口所属应用时，工具栏才显示跳转按钮。

在 **偏好设置 → 快捷键** 可另设重截、长截图、选区录屏、整屏复制、5 秒延时、暂存架和输入翻译的快捷键。菜单栏「录制选区」和对应快捷键可直接框选并进入录制选项；已有录制或剪辑窗口时会将它置前。遇到冲突，可改键或重试。截图时轻按 `Shift` 循环选择 HEX、RGB、HSL、HSV，按 `C` 复制色值，按 `P` 贴色卡。

### 翻译、AI 与朗读

从菜单栏选择「输入翻译」，或在翻译结果中编辑原文。按回车换行，⌘ Enter 提交。

1. 在 **偏好设置 → 语言工具 → 翻译** 中选择服务和目标语言。首次使用默认启用 Apple 离线翻译，请先在「系统设置 → 通用 → 语言与地区 → 翻译语言」下载源语言和目标语言。可添加系统词典查询单个英语单词。选择「自动」时，中文译为英语，其他输入译为中文。
2. 兼容 OpenAI 的模型先在「AI 模型」配置，再添加到「翻译」。每次只使用一个模型，默认选择列表中第一个已启用且适用于原文的模型。有多个可用选项时，点击译文上方的「服务商 / 模型名」标题栏即可切换翻译服务并重新翻译。切换目标语言时保留当前模型，同一会话切回已翻译过的语言时会复用完整结果。可通过辅助功能验证的可编辑选区支持「回填选区」，校验失败时可手动复制译文。
3. 在 **语言工具 → 语音朗读** 中选择 macOS、Edge TTS、OpenAI、Gemini、火山引擎或通过 JavaScript 自定义的服务。在线合成失败时，Kairo 会切换到 macOS 系统语音。

在线朗读会在内存中播放音频，并在朗读长文时预取下一段。OpenAI 优先请求 PCM，Gemini 优先请求 SSE，火山引擎逐块解析返回的音频。Edge TTS 和只返回完整文件的服务会在每段收齐后播放。

自定义服务的 `buildRequest(task)` 可在 `headers`、`body` 之外返回 `pcmRate: 24000`，表示按 24 kHz 单声道 PCM16LE 播放。二进制流留空 `audioPath`；若每条 SSE 消息是 `data: {"result":{"audio":"…"}}`，设置 `audioPath: "result.audio"` 来解码 Base64。返回完整 MP3 或 WAV 时省略 `pcmRate`。

### 隐私与本地存储

截图、标注、贴图、Vision OCR、Apple 翻译和系统词典均在本机运行，无需 API Key。使用在线翻译时，原文只发送给当前选中的服务。离线翻译失败时不会自动切换到在线服务。AI 动作和模型 OCR 会把相应文字或图片发送到你配置的服务。使用在线朗读时，服务会收到要朗读的文本。

偏好设置保存在 `~/Library/Application Support/Kairo/config.json`。模型和朗读服务的 API Key、Access Token 使用 AES-256-GCM 加密后写入 `encryptedCredentials`，解密密钥保存在同目录的 `.credentials.key`。两个文件仅当前用户可读写。从 v0.3.0–v0.3.2 升级时，Kairo 会一次性读取旧钥匙串条目，验证本地密文可还原全部密钥后再删除旧条目。`.kairo` 备份不包含密钥。

### 自动化

Kairo 运行期间，可以通过应用内的可执行文件向本地 Unix 套接字发送指令。例如，截图或静默识别文字：

```bash
/Applications/Kairo.app/Contents/MacOS/Kairo --action capture
/Applications/Kairo.app/Contents/MacOS/Kairo --url kairo://silent-ocr
```

也可通过系统链接 `kairo://long-shot`、`kairo://shelf`、`kairo://input-translate` 或 `kairo://batch-ocr` 打开对应界面。链接不接收路径、正文等附加参数。`grab-translate` 和 `pin-clipboard` 仅允许应用内或本机 CLI/IPC 调用。实时悬浮选源可通过 `kairo://live-pin`、`kairo://live-pin-window` 与 `kairo://live-pin-display` 打开（不接收参数）。更多指令见[支持的动作列表](internal/ipc/ipc.go)。

## 从源码构建

安装 [Go](https://go.dev/dl/) **1.27.4 或更高版本**，以及包含 Swift 和 macOS SDK 的 Xcode 或 Xcode Command Line Tools。

```bash
git clone https://github.com/xkrfer/kairo.git
cd kairo
make build-app
open build/Kairo.app
```

构建脚本会编译 Swift 原生桥接库和 Go 主程序，生成 `build/Kairo.app` 并验证本地签名。

在 Apple 芯片 Mac 上构建后，运行 `bash .github/scripts/package-macos.sh`。脚本使用 macOS 自带的 `hdiutil` 生成 ULMO 压缩的只读 DMG，挂载镜像并校验应用内容、签名和「应用程序」链接，最后将 SHA-256 校验值写入 `build/release/checksums-macos.txt`。

仅在修改原始图标后，需要安装 Pillow 和 imagequant 并运行 `python3 scripts/brand.py` 更新构建资源。

## 发布正式版本

在 GitHub Actions 中选择 [Release](.github/workflows/release.yml) → **Run workflow**。未打标签的提交默认将最新正式版本的补丁号加一（例如 `v0.3.1` → `v0.3.2`），检查通过后自动创建标签。同一提交重跑会复用已有标签。要指定版本，直接推送 `vX.Y.Z` 标签即可。

构建时自动将版本号和构建号（Git 提交总数）写入应用包，偏好设置的「关于」直接读取应用版本，无需编辑源码。本地 `make build-app` 默认使用当前提交历史中的最高正式版本标签。流水线将 Apple Silicon（arm64）版 DMG 和 `checksums-macos.txt` 上传到 GitHub Release 草稿，检查更新说明后手动发布。

在 Actions Secrets 中配置 `MACOS_CERTIFICATE`（Developer ID Application 的 `.p12` 文件经 Base64 编码）和 `MACOS_CERTIFICATE_PASSWORD` 以启用正式签名。另配 `APPLE_ID`、`APPLE_TEAM_ID` 和 `APPLE_APP_PASSWORD`（App 专用密码）后，会自动公证 App 和 DMG 并附加公证票据。未配置证书时使用本地签名。

## 开发指南

| 命令 | 说明 |
| --- | --- |
| `make native` | 编译并准备 Swift 原生桥接库 |
| `swift test --package-path native/macos` | 运行原生测试 |
| `CGO_ENABLED=0 go test ./...` | 运行 Go 测试 |
| `make vet` | 运行 Go 静态检查 |
| `make lint` | 运行 `golangci-lint` |

菜单栏与全局快捷键入口位于 [`cmd/kairo`](cmd/kairo)。[截图浮层](internal/capture)、[结果窗口](internal/intel)和[偏好设置](internal/settings)使用 Go 编写，通过 [KairoNative](native/macos/Sources/KairoNative) 调用 ScreenCaptureKit、Vision 和 AppKit。

## 致谢

- [MyGo](https://github.com/egoist/mygo) 和 [Lobe MyGo](https://github.com/Dormxb/lobe-mygo) — 原生界面与组件
- [moejs](https://github.com/MoeForge/moejs) — 自定义朗读和图片上传脚本的 JavaScript 运行时
- [edge-tts-go](https://github.com/wujunwei928/edge-tts-go) — Edge 语音合成

Kairo 在截图选区、浮动工具栏、标注和贴图的交互与视觉设计上借鉴了 [PixPin](https://pixpin.com)、[MSnip](https://github.com/xy-tuoren/MSnip)、[Snipaste](https://www.snipaste.com) 和 [Shottr](https://shottr.cc)。感谢这些工具的开发者！

## 许可证

[GNU General Public License v3.0](LICENSE)
