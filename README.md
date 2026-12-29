# 钉钉回放视频下载工具

下载钉钉直播回放视频，支持多线程下载、加密视频解密、批量下载，自动转换为 MP4 格式。

保存的文件按「标题_发布时间」命名（如 `周会_20250101_080000.mp4`），降低同名视频覆盖风险；接口未返回发布时间时仍只使用标题。

> **项目来源说明**：本项目（`inchme/GoDingtalk`）基于原作者项目 **[NAXG/GoDingtalk](https://github.com/NAXG/GoDingtalk)**（基线提交 `4ea8462`）进行二次开发与优化，继续遵循 MIT 许可证，并保留 100% 原有命令行参数兼容。感谢原作者的开源贡献！

## 相比原版的主要改动

- **零命令行交互与批量下载**：双击 `.exe` 直接进入简洁的交互窗口（不闪退），直接粘贴单条/多条链接或拖入一个或多个 `urls.txt`（也可直接拖到 `.exe` 图标上）按空回车即下；内置极简数字菜单（`1` 剪贴板读取下载、`2` 重新登录、`3` 打开保存目录、`4` 修改保存目录、`0` 退出）；支持钉钉分享文案 URL 自动提取、自动去重、跳过已下载同名非空 `.mp4`、登录过期途中自动提示续登，以及失败后按 `1` 重试 / `2` 导出 `failed_urls.txt`。高级选项（`-thread`、`-overwrite` 等）仍可通过命令行参数或 `config.json` 配置。
- **Windows 零门槛适配**：未安装 Chrome 时自动回退使用系统自带的 **Microsoft Edge**；缺少 FFmpeg 时交互提示一键自动安装（优先 `winget`，回退下载便携版 `ffmpeg.exe` 到程序同目录，并额外检测 `C:\ffmpeg\bin` 与 WinGet 默认路径）；独立控制台防闪退暂停、ANSI 进度条启用与窗口标题设置；剪贴板短暂占用自动重试；Windows 文件名合规清理（过滤控制字符、裁剪末尾空格/点、避开 `CON`/`NUL`/`COM1` 等保留设备名）。
- **下载器与稳定性加固**：FFmpeg 先输出临时文件再原子重命名为最终 `.mp4`（避免中断留下残缺文件）；进度条实时显示下载速度与 ETA 且单调稳定到达 `100%`；修复分片下载提前失败时的 goroutine 泄漏、关闭进度条时的死锁、进度条打印竞态、`Write`/`Close` 未检错、UTF-8 BOM / 截断 `#EXT-X-STREAM-INF:` / AES 十六进制 `0x...` IV 与填充越界问题；`ResolveURL` 改用标准库 `url.ResolveReference`；增加分片失败退避重试与真实底层错误透传；监听 `SIGINT`/`SIGTERM` 清理活跃临时目录；自动创建保存目录与 Cookies 父目录；查询参数做 URL 编码。
- **构建与发版优化**：`build.sh` 开启 `set -euo pipefail` 并注入 `main.Version`；`.github/workflows/release.yml` 支持网页一键 `workflow_dispatch` 发版；补充云环境配置 `.agents/environment.json` 与单元测试。

完整的版本变更记录请查看 [CHANGELOG.md](./CHANGELOG.md)。

## 前提条件

- **FFmpeg** (用于视频格式转换，程序在下载前会自动检查是否可用；Windows 下缺少时可按提示**一键自动安装**，支持优先调用 `winget` 或自动下载便携版 `ffmpeg.exe` 到程序同目录，也可手动放入)
- **Google Chrome** (用于自动登录获取 Cookies；Windows 下未安装 Chrome 时会自动回退使用系统自带的 **Microsoft Edge**)

## 安装

### 直接下载

从 [GitHub Releases](https://github.com/inchme/GoDingtalk/releases) 下载对应平台的可执行文件（仓库 Actions 亦支持网页一键触发 `workflow_dispatch` 发版）。

### 从源码构建

```bash
git clone https://github.com/inchme/GoDingtalk.git
cd GoDingtalk
go build -o GoDingtalk .
```

## 使用方式

### 直接双击运行（无需打开 PowerShell）

Windows 下直接双击 `GoDingtalk.exe` 即可进入简洁的交互窗口（出错或完成不会闪退，进度条实时显示下载速度与 ETA）：

1. **直接粘贴或拖入下载**：粘贴 1 条或多条回放链接（每行一条，支持直接粘贴钉钉分享文案），或拖入一个或多个 `urls.txt`，按一次**空回车**即可开始下载（也可直接把 `urls.txt` 拖到 `GoDingtalk.exe` 图标上）。批量任务会自动去重并跳过已存在的同名非空 `.mp4` 文件。
2. **极简数字菜单**：
   - `1`：读取剪贴板中的链接并立即开始下载（支持多行）
   - `2`：重新打开浏览器登录钉钉并更新 Cookies
   - `3`：在文件管理器中打开当前保存目录
   - `4`：修改视频保存目录（可直接拖入文件夹，自动保存到 `config.json`）
   - `0`：退出程序（正在粘贴多条链接时按 `0` 清空待下载列表）
3. **自动引导**：登录过期或缺少 FFmpeg 时会自动询问是否立即处理（按回车即可）；批次存在失败链接时，会自动提示输入 `1` 立即重试或 `2` 导出到 `failed_urls.txt`。

> 线程数（`-thread`）、强制覆盖（`-overwrite`）等进阶选项仍可通过命令行参数或 `config.json` 调整。

### 命令行下载单个视频

```bash
./GoDingtalk -url="https://n.dingtalk.com/dingding/live-room/index.html?roomId=XXXX&liveUuid=XXXX"
```

### 指定 Chrome 路径

如果系统安装了多个 Chrome 版本，或 Chrome 不在标准路径：

```bash
# macOS
./GoDingtalk -url="..." -chromePath="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"

# Windows
./GoDingtalk.exe -url="..." -chromePath="C:\Program Files\Google\Chrome\Application\chrome.exe"

# WSL (指定 Windows 版 Chrome)
./GoDingtalk -url="..." -chromePath="/mnt/c/Program Files/Google/Chrome/Application/chrome.exe"
```

### 批量下载

创建文本文件（如 `urls.txt`），每行一个 URL（`#` 开头的行会被忽略）：

```bash
./GoDingtalk -urlFile="urls.txt"
```

### 全部参数

```bash
./GoDingtalk -h
```

| 参数 | 说明 | 默认值 |
|------|------|--------|
| `-url` | 回放 URL | |
| `-urlFile` | 包含回放 URL 的文件路径 | |
| `-thread` | 下载线程数 | 10 |
| `-saveDir` | 视频保存目录 | video/ |
| `-overwrite` | 已存在同名非空 `.mp4` 文件时强制重新下载并覆盖 | false |
| `-videoList` | 视频列表文件路径，记录已下载的视频标题 | |
| `-config` | 配置文件路径 | |
| `-login` | 强制重新登录获取 Cookies | |
| `-cookies` | Cookies 文件路径 | |
| `-httpTimeout` | HTTP 超时时间（秒，作用于全部请求含分片下载） | 30 |
| `-chromeTimeout` | Chrome 登录超时时间（分钟） | 20 |
| `-chromePath` | Chrome/Chromium 可执行文件路径 | 自动查找 |
| `-version` | 显示版本号 | |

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

命令行参数优先级高于配置文件。

## 免责声明

本工具仅供学习和研究目的。下载的视频仅供个人学习使用，请勿传播或用于商业用途。

## 参考与致谢

- 原项目（原作者）：[NAXG/GoDingtalk](https://github.com/NAXG/GoDingtalk)
- M3U8 下载器: https://gitee.com/edmund-shelby/m3u8-downloader

## 许可证

MIT License
