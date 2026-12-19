<div align="center">
  <a href="https://github.com/xkrfer/kairo">
    <img src="assets/brand/logo.png" width="88" height="88" alt="Kairo">
  </a>

  <h1>Kairo</h1>

  <p>A native macOS menu bar app for screenshots, OCR, and translation.</p>

  <p><strong>English</strong> · <a href="README_zh_CN.md">简体中文</a></p>

  <p>
    <a href="packaging/Info.plist"><img src="https://img.shields.io/badge/macOS-14%2B-2563eb?style=flat-square" alt="macOS 14+"></a>
    <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/xkrfer/kairo?style=flat-square&amp;color=0ea5e9" alt="Go version"></a>
    <a href="https://github.com/xkrfer/kairo/actions/workflows/build-macos.yml"><img src="https://img.shields.io/github/actions/workflow/status/xkrfer/kairo/build-macos.yml?style=flat-square&amp;label=macOS%20build" alt="macOS build"></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0-10b981?style=flat-square" alt="GPL-3.0"></a>
  </p>

  <p>
    <a href="#features">Features</a> ·
    <a href="#screenshots">Screenshots</a> ·
    <a href="#download">Download</a> ·
    <a href="#usage">Usage</a> ·
    <a href="#build-from-source">Build</a> ·
    <a href="#development">Development</a>
  </p>
</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="snapshots/en/translate-dark.png">
    <img src="snapshots/en/translate.png" width="92%" alt="Kairo showing an English passage and its Chinese translation side by side">
  </picture>
</p>

## Features

- **Capture and annotate.** Select a window or drag out a region. Add arrows, editable text, and numbered steps, then copy, save, or pin the result. Use a background template to add padding, rounded corners, and a shadow.
- **Capture long pages.** Extend a capture in either direction on one axis, or let Kairo scroll for you.
- **Record an area.** Capture system audio and narration, pause, annotate, cut, crop and change speed. Copy or save the result as MP4 or GIF.
- **Upload images.** Copy the annotated image and upload it to S3-compatible storage or a custom JavaScript destination in the background.
- **Keep a reference on screen.** Pin a screenshot or clipboard image above other windows. Zoom, rotate, adjust opacity, or let clicks pass through to the app underneath.
- **Extract text offline.** Apple Vision reads text, QR codes, and barcodes on your Mac. Copy text directly to the clipboard or append successive selections.
- **Translate and read aloud.** Translate a screenshot or selected text. Compare the original and the streaming translation, copy either side, or listen to it. Single English words open a dictionary-style result.
- **Run AI actions.** Explain a passage, summarize a document, polish a draft, or create a custom prompt and assign a shortcut.

## Screenshots

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="snapshots/en/speech-dark.png">
    <img src="snapshots/en/speech.png" width="92%" alt="Speech preferences with OpenAI selected and fields for the service URL, model, voice, and API key">
  </picture>
</p>
<p align="center"><sub>Speech preferences with OpenAI selected. The previews use sample content and follow GitHub’s light or dark theme.</sub></p>

## Download

Kairo requires **macOS 14 Sonoma or later**. Open a successful [macOS build](https://github.com/xkrfer/kairo/actions/workflows/build-macos.yml) and download **Kairo-macos-adhoc** under **Artifacts**. Sign in to GitHub to download artifacts. Extract the archive, unzip `Kairo.app.zip`, and move `Kairo.app` to Applications.

These builds are ad-hoc signed. If an artifact has expired or you need a build for your Mac’s architecture, [build from source](#build-from-source).

## Usage

Open Kairo and look for its icon in the menu bar. In **Preferences → Permissions**, grant **Screen Recording** to capture the screen and **Accessibility** to translate text selected in other apps.

**Launch at Login:** Open Kairo from Applications, enable **Launch at Login** in **Preferences → General**, then click **Save**. Click **Open Login Items…** to review or approve Kairo in System Settings. The switch refreshes when you return to Preferences.

Press **⌥ 1** and drag over a region. Choose **OCR** to extract text, locally by default. In the menu bar, **More Capture Options** lets you copy or save the screen under the pointer, or start a 3, 5 or 10 second countdown. Press **Esc** or choose Cancel in the menu to stop the timer.

**Recapture:** **Recapture Last Area** grabs fresh pixels from the same area and copies them. Changes to display layout or scale bring up a new selection. If the previous selection contained mosaic, blur or erasure, the editor opens first. Recapture never repeats translation or upload.

**Scrolling capture:** Before annotating, choose **More Tools → Scrolling Capture** or **Horizontal Scrolling Capture**. Scroll slowly in either direction along that axis. Kairo tries to keep fixed headers and footers only once. **Auto-scroll** requires Accessibility and moves down or right. It pauses if the page stops moving, alignment becomes uncertain or another window covers the target. For repeated rows, scroll back or include distinctive details such as line numbers. The limit is 200 frames or 60,000 pixels along the scrolling axis. **Finish** copies and pins the image. Choose **Edit first** to crop, annotate or cover sensitive details. Press **Esc** to cancel.

**Review a join:** Click **Seam** to pause capture and auto-scroll. Orange ticks mark the latest join. Use the arrows to pan along it. Adjust by 1 or 8 pixels at a time, up to ±32 pixels within the overlap. Positive values keep more content. **0 px** restores the automatic result. Finish directly or resume capture. After **Undo Last Join**, scroll back to overlapping content before resuming. Restart auto-scroll separately.

**Screen recording:** Before adding marks, choose **More Tools → Record Area**. Check the red outline and optionally enable the cursor and a three-second delay. Audio defaults to **Silent**. System audio excludes Kairo itself. On macOS 15 or later you can also highlight clicks and record the microphone alone or alongside system audio. Kairo requests microphone access only after you select it and click **Record**. Pause stops capture. Resume or go straight to review. The five-minute limit counts recorded time only.

**Live annotations:** Enable this before recording. Use the pen, highlighter, arrow, rectangle, ellipse or spotlight. Click with **Step** for a number or drag for a numbered arrow. With **Text**, type in the toolbar and click to place the label. **Fade 3s** applies to newly completed marks. Choose **Interact** to control the app underneath. Undo, redo and clear affect future frames only.

**Finish Now:** While recording or paused, copy an MP4 or GIF without opening the editor. GIFs are limited to 30 seconds. If audio tracks are missing, export fails or the clipboard changes while copying, the editor opens for review and retry.

**Edit recordings:** Click a segment or drag along the filmstrip to seek. Space plays or pauses. Use `←` / `→` to step between frames, or hold `Shift` to move one second at a time. Set in/out points at the playhead. To remove a section, press `S` or `⌘ B` at each end, select the middle segment and press `⌫`. Drag the selected segment’s white handles to shorten it or recover deleted frames between segments. Press `Esc` to cancel or release to commit a single undoable edit.

**Pin Frame:** Click **Pin Frame** or Option-click **Copy Frame** to pin the cropped frame at the playhead without changing the clipboard. Select text, annotate or save the pin. It stays open even if you discard the recording.

**Crop and export:** Choose **Crop Frame** to draw a freeform crop on the full frame or choose 16:9, 4:3, 1:1 or 9:16. Drag inside to move, drag a corner to resize, press Return to apply or `Esc` to cancel. **Copy Frame** copies the cropped PNG and keeps the editor open. Preview or export at 0.5×, 1×, 1.5× or 2×. Audio follows the edits. MP4 mixes both sources unless you choose **Mute** to remove audio. GIFs are silent and require the edited duration before and after changing speed to be at most 30 seconds. Choose a maximum edge and frame rate of 640 px / 8 fps, 960 px / 10 fps (default) or 1280 px / 15 fps. Copy the finished clip to paste it as a file. Discarding or successfully exporting removes the temporary original.

**Local OCR:** Long images are recognized in overlapping strips and merged by position. **Keep lines** preserves line breaks. **Read as Code** reruns Vision without dictionary correction, estimates spacing and indentation and displays monospaced text. **Restore Text** brings back the original result. Copy regular tables as Markdown or TSV, including empty cells. Code recognition and table export use only the latest capture. Model-based OCR returns plain text. **Batch OCR (on device)** runs Vision on selected images in sequence.

**Review and rerun OCR:** Choose **View Image** to compare the latest image with its text or **Pin Image** to keep it on the desktop. **Rerun OCR** lets you use Vision or a configured vision model once without changing your default. Choosing **Send image to…** sends only that image to the named service. In continuous mode, a successful retry replaces just the last excerpt. Failed or empty retries keep the previous text.

**Use OCR results:** The panel shows line and character counts. Copy, speech and **Edit & Translate** use highlighted text, or the entire result if nothing is selected. Review and edit the text before submitting it to translation services.

**Continuous OCR:** Turn on **Continuous OCR** in the OCR result window to pin it. Click **Select next area**, drag over another region, and release to append the text. Repeat as needed, then click Copy to copy all excerpts. Turn the switch off to replace the text on the next recognition. **⌥ C** copies silently without appending. Drag the title bar to move the window or an edge or corner to resize it.

**Originals and shelf:** Use `,` and `.` during capture to browse full-screen originals. Browse recent area thumbnails or clear originals under **More Capture Options**, or disable history in Capture preferences. **Add to Shelf** stores rendered screenshots. Select items for batch OCR, join them vertically or horizontally, or open **Collage Preview** to change order, columns, spacing, alignment and fill. Both collections stay in memory, with up to 10 items each and a shared 128 MiB default budget. Shelf items take priority.

**Edit a collage:** Select a thumbnail to rotate, flip, restore or remove it. **Crop & Annotate** lets you crop or annotate a tile in place. Press ⌘ S to apply or Esc to cancel. The shelf originals stay intact. Adjust padding, tile corners and output scale (25%–200%). **Edit Whole Collage** opens the flattened result in the editor.

**Right-click a pin** to crop and annotate a finished image, run OCR, translate, analyze with AI, save, adjust zoom/opacity, or close pins.

**Export:** Enter a watermark in Output preferences, use `{date}` for today's date, or leave it blank to disable. Copies, files and uploads include the watermark; OCR, pins and shelf items use clean images. Save As supports PNG, JPEG and, when available, HEIC.

**Paste in Finder or terminals:** Enable **Adapt Paste for Finder and terminals** in Output preferences. Newly copied screenshots paste as files in Finder, as paths in Terminal, iTerm2, Ghostty and other supported terminals, and as images elsewhere. A temporary PNG is created only on a file or path request. Copying something else ends adaptation. Temporary PNGs and copied video or GIF exports live in a private temporary folder. Kairo removes copies older than 24 hours at startup.

Use **More Tools** to hide the watermark for this capture or spotlight multiple areas. Duplicate a selected annotation with ⌘ D or copy and paste it inside the canvas with ⌘ C / ⌘ V. In a capture, editor or pin, ⌘ S opens Save As. Hold ⌥ to drag a PNG from a pin's upper-right corner. Enable the quick action card in Output preferences to edit, pin or reveal a saved file in Finder.

**Image upload:** In **Preferences → Image Upload**, enable uploads, configure S3 or a custom JavaScript uploader, and save. Leave the endpoint blank for AWS S3, or enter the S3 API endpoint for R2, B2 or MinIO. Set the bucket, optional prefix, region (`auto` for R2), access key and secret. Choose **Copy and Upload** in the capture toolbar. Copy alone never uploads.

**Back up settings:** In **Preferences → Backup**, select groups and click **Export** to write your saved settings to a `.kairo` file. To restore, click **Choose**, confirm the groups, review the settings and click **Save**. Backups exclude API keys, custom speech scripts, and image upload settings. On a new Mac, re-enter keys and check your output folders.

**Pin shortcuts:** `F` centers and fits the pin to the screen, `O` toggles 55% opacity for comparison, and `P` toggles click-through. Use `R` to rotate, `H` to flip horizontally, `E` to edit, `T` for OCR, `Y` to translate, and `⌘ S` to save. Choose **Restore Mouse Interaction** in the menu bar to make pins clickable again.

### Default shortcuts

| Shortcut | Action |
| --- | --- |
| `⌥ 1` | Capture and annotate |
| `⌥ S` | Translate a screen region |
| `⌥ C` | Copy recognized text without opening a window |
| `⌥ D` | Translate selected text |
| `⌥ Q` | Analyze a screenshot with a vision model |
| `⌥ 3` | Pin clipboard content |
| `⌥ H` | Hide or show all pins |

In **Preferences → Shortcuts**, optionally bind recapture, scrolling capture, area recording, full-screen copy, a five-second timer, the shelf and typed translation. **Record Area** in the menu bar or its shortcut brings an existing recorder or clip editor to the front. Otherwise, select an area to review recording options. Reassign unavailable keys or retry registration. During capture, tap `Shift` to cycle HEX, RGB, HSL and HSV. Press `C` to copy the value or `P` to pin a color card.

### Translation, AI, and speech

Choose **Type to Translate** from the menu bar or edit the original text from a translation result. Return starts a new line; ⌘ Return submits.

1. In **Preferences → Translate**, choose services and a target language. New installations use Apple offline translation (macOS 15+). Download both languages in **System Settings → General → Language & Region → Translation Languages**. Add the system dictionary for single English words. **Auto** translates Chinese to English and other input to Chinese.
2. Configure OpenAI-compatible models in **AI Models** and add them in **Translate**. Kairo uses one model at a time, starting with the first enabled model that supports the input. When several are available, click anywhere in the **Provider / Model** header above the translation to switch services and translate again. Changing the target language keeps the selected model. Switching back to a previous language reuses completed results in the same session. **Replace selection** is available for editable selections that support macOS Accessibility. If verification fails, copy the translation instead.
3. In **Text to Speech**, choose macOS, Edge TTS, OpenAI, Gemini, Volcengine, or a custom JavaScript provider. Kairo falls back to macOS speech if online synthesis fails.

### Live bilingual captions

1. In **Preferences → Live Captions**, choose a recognition provider. New configurations default to **Apple Speech (on device)**. No API key is required. Select the spoken language, initially US English. The menu shows installed languages. On macOS 26 or later, click **Download languages**, search for Japanese or `ja-JP`, then click **Download and use**. The source language changes after installation. On older systems, add languages under **System Settings → Keyboard → Dictation**. If a language becomes unavailable, Kairo stops recognition without switching to a network service. Upgrades preserve configured Realtime providers.
2. Choose a target language and translator. Bilingual mode is the default. Choose originals only to turn off translation. Captions appear in phrases. A stable phrase can get a preview translation after about 0.6 seconds. The full sentence updates in place. Optional AI editing uses a separate model and starts off. If editing times out, translation uses the original transcript. If translation fails, the previous translation stays visible. Retry individual lines during capture.
3. Choose **System audio (all apps)** or one running app under **Audio source**. The list refreshes each time you open it. System audio captures Mac playback except Kairo, without microphone input or changes to speaker or headphone output. Choosing a browser includes its tabs.
4. Start Live Captions from the menu bar. Check the audio source and recipients, then grant Screen & System Audio Recording permission. On macOS 26 or later, Apple Speech uses installed on-device models. On earlier systems, allow Speech Recognition and enable Dictation. If the app disappears or recognition stops, captions pause. Resume to pick up live audio.
5. The panel fits about three short bilingual pairs by default. Drag to move it or drag an edge to resize it. Hover to expand, copy all captions, switch modes, change text size or lock the panel. Locking passes clicks through to the player. Unlock or reset the panel from the menu bar. Preferences → Shortcuts offers start/stop, pause/resume, lock and mode bindings.
6. Scroll up to review earlier lines. New captions accumulate without moving your reading position. Click **Back to live** or scroll to the bottom to follow again. Silence and pauses preserve the text. After stopping, you can review or copy the transcript. Closing the panel, starting another session or quitting clears it.

**Speech models.** Apple supplies speech models separately from offline translation packs. Cancel or retry a download in Preferences. After cancellation Kairo keeps the current language, though macOS may complete shared downloads in the background. If you reach the system limit, release another language reservation to free a slot. macOS decides when to remove the files. Restart captions after changing the source language.

**Online recognition.** Select OpenAI Realtime or a compatible service to configure its WebSocket URL, key, model and language. Defaults are `wss://api.openai.com/v1/realtime?intent=transcription` and `gpt-live-transcribe`. Kairo splits audio locally for this model and `gpt-transcribe`. Other models require server-side voice activity detection. Only loopback addresses may use `ws://`. Enter the key in the dedicated field, never in the URL.

**Privacy and costs.** Apple Speech keeps audio on this Mac. To also keep text local, turn off AI editing and choose originals only or Apple offline translation. Online recognition receives audio. Online editing and translation each receive text when enabled and may incur separate charges. Each turn can trigger one preview and one full translation. For unfinished sentences, an online model can use the next phrase for one revision. Pausing or stopping ends capture and cancels requests. Kairo keeps captions in memory and saves no audio. Copying places the transcript on the system clipboard. Each provider has its own retention policy. Caption settings are local to this Mac. Backups exclude recognition keys.

### Privacy and storage

Screenshots, annotations, pins, Vision OCR, Apple translation and system dictionary lookup work locally without an API key. Online translation sends the source text only to the selected service. Offline failures do not trigger an online fallback. AI actions and model-based OCR send text or images to configured services. Online speech services receive the text you ask them to read.

Kairo stores preferences in `~/Library/Application Support/Kairo/config.json`. Model and speech API keys and access tokens are encrypted in `encryptedCredentials` using AES-256-GCM. The local key is in `.credentials.key` in the same folder. Both files are owner-only. When upgrading from v0.3.0–v0.3.2, Kairo reads the old Keychain item once and removes it after verifying the encrypted copy. Portable `.kairo` backups exclude credentials.

### Automation

With Kairo running, send an action to its local Unix socket through the app executable:

```bash
/Applications/Kairo.app/Contents/MacOS/Kairo --action capture
/Applications/Kairo.app/Contents/MacOS/Kairo --url kairo://silent-ocr
```

System links such as `kairo://long-shot`, `kairo://shelf`, `kairo://input-translate` and `kairo://batch-ocr` open their respective interfaces. Links accept no extra parameters, file paths or text. `grab-translate` and `pin-clipboard` require an in-app action or local CLI/IPC. See the [supported actions](internal/ipc/ipc.go) for additional commands.

## Build from source

Install [Go](https://go.dev/dl/) **1.27.4 or later** and Xcode or the Xcode Command Line Tools with Swift and the macOS SDK.

```bash
git clone https://github.com/xkrfer/kairo.git
cd kairo
make build-app
open build/Kairo.app
```

The build compiles the Swift bridge and Go executable, assembles `build/Kairo.app`, and verifies its ad-hoc signature.

## Releases

In GitHub Actions, select [Release](.github/workflows/release.yml) → **Run workflow**. For an untagged commit, the workflow increments the highest stable tag's patch number (e.g. `v0.3.1` → `v0.3.2`) and creates the tag after successful checks. Reruns reuse the commit's existing tag. To choose a specific version, push a `vX.Y.Z` tag instead.

The build writes the version and build number (Git commit count) into the app bundle. Preferences → About reads the bundle version directly. No source edits are needed. Local `make build-app` uses the highest stable tag reachable from HEAD. The workflow uploads the Apple Silicon (arm64) DMG and `checksums-macos.txt` to a GitHub Release draft. Review the notes and publish the draft manually.

For Developer ID signing, configure `MACOS_CERTIFICATE` (base64-encoded Developer ID Application `.p12`) and `MACOS_CERTIFICATE_PASSWORD` as Actions secrets. Add `APPLE_ID`, `APPLE_TEAM_ID` and `APPLE_APP_PASSWORD` (app-specific password) to notarize and staple both the app and DMG. Without a certificate, builds use an ad-hoc signature.

## Development

| Command | Purpose |
| --- | --- |
| `make native` | Build and stage the Swift bridge |
| `swift test --package-path native/macos` | Run the native tests |
| `CGO_ENABLED=0 go test ./...` | Run the Go tests |
| `make vet` | Run Go static checks |
| `make lint` | Run `golangci-lint` |

The menu bar and shortcuts start in [`cmd/kairo`](cmd/kairo). The [capture overlay](internal/capture), [result panels](internal/intel), and [preferences](internal/settings) are written in Go. [KairoNative](native/macos/Sources/KairoNative) connects them to ScreenCaptureKit, Vision, and AppKit.

## Credits

- [MyGo](https://github.com/egoist/mygo) and [Lobe MyGo](https://github.com/Dormxb/lobe-mygo) — native UI and components
- [moejs](https://github.com/MoeForge/moejs) — JavaScript runtime for custom speech requests and image uploads
- [edge-tts-go](https://github.com/wujunwei928/edge-tts-go) — Edge speech synthesis

Thanks to the creators of [MSnip](https://github.com/xy-tuoren/MSnip), [Snipaste](https://www.snipaste.com), and [Shottr](https://shottr.cc) for inspiring how Kairo handles screenshot selection, annotation, and pinning.

## License

[GNU General Public License v3.0](LICENSE)
