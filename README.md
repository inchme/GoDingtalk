# GoDingtalk · 钉钉直播回放下载工具（自用版）

一个开箱即用的钉钉直播回放下载工具：支持**单文件双击运行**、**多线程高速下载**、**加密回放自动解密**、**批量下载**，并自动合并转换为 `.mp4` 视频。

保存的视频默认按「`发布时间_标题.mp4`」命名（例如 `20250101_080000_周会.mp4`），并同步将文件的**创建日期**与**修改日期**设为直播发布时间，无论按名称还是按日期排序都能严格按开播先后排列并避免同名覆盖；接口未返回发布时间时仍使用标题。

> **项目来源与自用说明**：本仓库（`inchme/GoDingtalk`）为**个人自用修改版**，基于原作者 **[NAXG/GoDingtalk](https://github.com/NAXG/GoDingtalk)**（基线提交 `4ea8462`）按个人使用习惯进行二次开发与体验优化，继续遵循 MIT 许可证，并保留 100% 原有命令行参数兼容。感谢原作者的开源贡献！

## 核心特性

- **双击即用，无需 PowerShell**：Windows 下下载单个 `.exe` 直接双击打开，启动时自动检查登录状态、FFmpeg 与保存目录；采用极简 `1 / 2 / 3 / 4 / 0` 数字菜单，任务完成或出错不会闪退。
- **两步确认下载，单条 / 批量都顺手**：先按 `1` 进入下载模式，再自行粘贴单条或多条链接（支持整段钉钉分享文案，自动提取链接并去重）或拖入一个或多个 `urls.txt`（窗口会显示「`已拖入:`」及链接数），最后按**回车**才开始下载；也支持直接把 `urls.txt` 拖到 `.exe` 图标上批量下载。
- **Windows 零门槛适配**：未安装 Chrome 时自动回退使用系统自带的 **Microsoft Edge**；缺少 FFmpeg 时按提示一键自动安装（优先 `winget`，否则自动下载便携版 `ffmpeg.exe` 到程序同目录）。
- **断点省心、稳定落盘**：
  - 批量下载自动跳过保存目录中已存在的同名非空 `.mp4`；
  - FFmpeg 先输出临时文件，转码成功后再原子落盘，中断不会留下残缺视频；
  - 进度条实时显示下载速率与预计剩余时间（ETA）；
  - 途中登录过期自动提示续登，批次存在失败项时可直接按 `1` 重试或按 `2` 导出 `failed_urls.txt`。
- **完整兼容原版命令行**：原有 `-url`、`-urlFile`、`-thread`、`-saveDir`、`-videoList` 等全部参数与 `config.json` 保持兼容，并新增 `-overwrite` 强制覆盖选项。

## 快速开始（Windows 推荐）

### 1. 下载程序

前往 [GitHub Releases](https://github.com/inchme/GoDingtalk/releases) 下载最新版本：

- **普通 Windows 电脑（64 位）**：下载 `GoDingtalk_vX.Y.Z_windows_amd64.exe`
- **ARM 架构 Windows 电脑**：下载 `GoDingtalk_vX.Y.Z_windows_arm64.exe`
- **macOS / Linux**：下载对应 `darwin` / `linux` 可执行文件，或参考下方[从源码构建](#从源码构建)

### 2. 双击打开

直接双击 `.exe`，程序会自动检查登录状态、FFmpeg 与保存目录，界面如下：

```text
------------------------------------------------------------
登录状态: 未登录（请先输入 2 登录）
FFmpeg  : 已就绪
保存目录: D:\GoDingtalk\video
------------------------------------------------------------
  1. 下载
  2. 登录
  3. 打开保存目录
  4. 修改保存目录
  0. 退出
```

### 3. 开始下载

- **第一步（按需登录）**：打开后若显示「`登录状态: 未登录（请先输入 2 登录）`」，先输入 `2` 回车扫码登录钉钉；登录成功后会自动刷新显示「`登录状态: 已登录`」。
- **第二步（进入下载模式）**：输入 `1` 回车进入下载模式，然后自行粘贴 1 条或多条回放链接（支持整段钉钉分享文案），或把一个/多个 `urls.txt` 拖入窗口（会显示 `已拖入: ...` 及读取到的链接数量）。
- **第三步（按回车开始）**：确认添加完成，直接按一次**回车**才开始下载；若想取消并返回主菜单，输入 `0` 回车即可。
- **快捷方式（拖到图标上直接下）**：把整理好的 `urls.txt`（每行一条链接，`#` 开头为注释）直接拖放到 `GoDingtalk.exe` 图标上即可自动批量下载。

**自动引导说明**：
- **缺少 FFmpeg**：下载前会自动询问是否一键安装，直接回车即可；也可手动将 `ffmpeg.exe` 放到程序同目录。
- **途中登录过期**：批量下载期间遇到登录过期时会自动询问是否立即续登。
- **部分链接失败**：批次结束后自动提示按 `1` 立即重试失败项，或按 `2` 导出到 `failed_urls.txt`（直接回车返回主菜单）。

## 运行环境

- **浏览器**：Google Chrome 或 Windows 自带的 **Microsoft Edge**（仅用于首次或过期时扫码登录获取 Cookies）。
- **FFmpeg**：用于合并转换 `.mp4`。程序会自动查找系统 `PATH`、程序同目录、`C:\ffmpeg\bin` 与 WinGet 目录；Windows 下缺失时可按交互提示一键自动安装。

## 相比原版（NAXG/GoDingtalk）的主要改动

- **交互与批量体验**：新增双击交互模式与极简数字菜单（`1. 下载` / `2. 登录` / `3. 打开保存目录` / `4. 修改保存目录` / `0. 退出`）；启动自动检查登录状态并在登录后即时刷新；下载模式采用「先按 `1` → 粘贴链接或拖入 `.txt`（显示 `已拖入:`）→ 按回车开始」的两步确认流程；支持分享文案链接提取、拖放 `.exe` 图标批量下载、自动去重、跳过已存在非空 `.mp4`、途中续登以及失败重试/导出。
- **Windows 零配置适配**：自动回退 Microsoft Edge、交互一键安装 FFmpeg、独立控制台防闪退暂停与 ANSI 进度条、文件名过滤控制字符与 Windows 保留设备名（`CON`、`NUL`、`COM1` 等）、误拖文件夹时提示改用菜单 `4`。
- **下载器与稳定性加固**：保存文件名改为发布时间前置（`发布时间_标题.mp4`），并自动将文件的创建日期与修改日期同步为直播开播时间（Windows 原生 `SetFileTime`，macOS/Linux `os.Chtimes`），无论按名称还是日期排序都能严格对应（同时裁剪标题末尾空格/点并保留超长标题哈希防重名）；FFmpeg 原子落盘防残缺文件、实时速度与 ETA 进度条、修复并发 goroutine 泄漏与进度条死锁/竞态、完善 M3U8 解析（UTF-8 BOM、截断主列表、RFC 8216 十六进制 IV、PKCS5 边界校验、标准 URL 解析）、拒绝空/空白 `LV_PC_SESSION` Cookie、统一带发布时间标题的控制字符清理、分片退避重试与真实错误透传、监听中断信号清理临时目录。
- **构建与发版**：构建脚本注入版本号；GitHub Actions 支持标签自动构建与网页端 `workflow_dispatch` 一键发版；补充自动化单元测试。

完整的逐版本变更日志与技术细节请查看 [CHANGELOG.md](./CHANGELOG.md)。

## 进阶用法（命令行与配置文件）

仍完整支持原版命令行方式，适合脚本或自动化场景：

### 命令行下载单个视频

```bash
./GoDingtalk -url="https://n.dingtalk.com/dingding/live-room/index.html?roomId=XXXX&liveUuid=XXXX"
```

### 命令行批量下载

创建文本文件（如 `urls.txt`），每行一个 URL（`#` 开头为注释）：

```bash
./GoDingtalk -urlFile="urls.txt"
```

也可直接把链接或 `urls.txt` 作为位置参数传入（与 Windows 拖放图标行为一致）：

```bash
./GoDingtalk urls.txt
```

### 指定浏览器路径

如系统安装了多个 Chrome/Edge 版本或位于非默认路径：

```bash
# macOS
./GoDingtalk -url="..." -chromePath="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"

# Windows
./GoDingtalk.exe -url="..." -chromePath="C:\Program Files\Google\Chrome\Application\chrome.exe"

# WSL (指定 Windows 版 Chrome)
./GoDingtalk -url="..." -chromePath="/mnt/c/Program Files/Google/Chrome/Application/chrome.exe"
```

### 全部命令行参数

运行 `./GoDingtalk -h` 可随时查看完整帮助：

| 参数 | 说明 | 默认值 |
|------|------|--------|
| `-url` | 回放 URL | |
| `-urlFile` | 包含回放 URL 的文件路径 | |
| `-thread` | 下载线程数（范围 `1`–`100`） | `10` |
| `-saveDir` | 视频保存目录 | `video/` |
| `-overwrite` | 已存在同名非空 `.mp4` 文件时强制重新下载并覆盖 | `false` |
| `-videoList` | 视频列表文件路径（支持 `.txt` / `.m3u` / `.m3u8` / `.dpl`） | |
| `-config` | 配置文件路径 | `.goDingtalkConfig/config.json` |
| `-login` | 强制重新登录获取 Cookies | `false` |
| `-cookies` | Cookies 文件路径 | `.goDingtalkConfig/cookies.json` |
| `-httpTimeout` | HTTP 超时时间（秒，作用于全部请求含分片下载） | `30` |
| `-chromeTimeout` | 浏览器登录超时时间（分钟） | `20` |
| `-chromePath` | Chrome / Chromium / Edge 可执行文件路径 | 自动查找 |
| `-version` | 显示版本号 | `false` |

### 配置文件

首次运行时会在可执行文件同级目录的 `.goDingtalkConfig/` 下自动生成 `config.json`：

```json
{
  "thread_count": 10,
  "save_directory": "video/",
  "cookies_file": ".goDingtalkConfig/cookies.json",
  "chrome_path": "",
  "chrome_timeout": 20,
  "http_timeout": 30
}
```

- 在交互界面输入 `4` 修改保存目录时，会自动写回此文件。
- 如需长期调整并发线程数或超时时间，可直接修改此文件；命令行参数优先级高于配置文件。

### 从源码构建

需要 Go 1.25 或更高版本：

```bash
git clone https://github.com/inchme/GoDingtalk.git
cd GoDingtalk
go build -o GoDingtalk .
```

## 常见问题

- **如何断点续下（只下载未完成的视频）？**
  批量任务默认跳过保存目录中已存在的同名非空 `.mp4` 文件，直接重新粘贴链接或拖入同一份 `urls.txt` 即可；如需强制覆盖，命令行加上 `-overwrite`。
- **下载提示未登录或 Cookies 过期怎么办？**
  在主菜单输入 `2` 重新扫码登录钉钉，或在命令行执行 `./GoDingtalk -login`。
- **如何调整下载速度 / 并发线程数？**
  修改 `.goDingtalkConfig/config.json` 中的 `thread_count`（默认 `10`，范围 `1`–`100`），或命令行使用 `-thread=16`。
- **下载中途关闭会留下垃圾文件吗？**
  转码先输出到临时目录再原子移动为最终 `.mp4`，正常完成或按 `Ctrl+C` 中断时都会自动清理临时目录。

## 免责声明

本工具仅供学习和研究目的。下载的视频仅供个人学习使用，请勿传播或用于商业用途。

## 参考与致谢

- 原项目（原作者）：[NAXG/GoDingtalk](https://github.com/NAXG/GoDingtalk)
- M3U8 下载器：https://gitee.com/edmund-shelby/m3u8-downloader

## 许可证

MIT License
