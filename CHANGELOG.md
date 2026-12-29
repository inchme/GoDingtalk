# 变更日志（CHANGELOG）

> 本仓库（`inchme/GoDingtalk`）为**个人自用修改版**，基于原作者项目 **[NAXG/GoDingtalk](https://github.com/NAXG/GoDingtalk)**（基线提交 `4ea8462`）进行二次开发与优化，继续遵循 MIT 许可证，并完整保留原有命令行参数兼容性。感谢原作者的开源贡献。

---

## v2.11.0 (2026-12-29)

### 文件时间同步
- **同步创建日期与修改日期为直播开播时间**：视频下载并转换完成后，自动将 `.mp4` 的系统时间属性对齐为直播发布时间（与 `YYYYMMDD_HHMMSS_标题.mp4` 文件名完全一致），无论按「名称」「修改日期」还是「创建日期」排序都能严格对应。
  - Windows（`filetime_windows.go`）：通过原生 Win32 `SetFileTime` 同时更新创建日期、访问日期和修改日期（含共享模式与最多 3 次重试，降低杀毒/资源管理器短暂占用导致失败的概率）；
  - macOS / Linux（`filetime_other.go`）：通过 `os.Chtimes` 更新访问与修改时间（macOS 下早于创建日期时会自动回溯创建日期）；
  - 仅在接口返回有效发布时间时执行；若文件系统不支持修改属性仅打印警告，不影响已完成的下载。

---

## v2.10.0 (2026-12-29)

对应合并：PR #8（`cc1e708`）

### 文件命名优化
- **发布时间前置（`发布时间_标题.mp4`）**：调整 `videoName` 命名顺序为 `YYYYMMDD_HHMMSS_标题.mp4`（例如 `20261221_152934_15图形-空间重组1.mp4`），在文件管理器中按「名称」排序即可直接按直播时间先后排列。
- **Windows 末尾字符与边界兼容**：自动裁剪标题末尾的空格与点（`.`），确保 `sanitizeFileName` 处理结果完全一致；空标题或纯点/空格标题直接返回 `YYYYMMDD_HHMMSS`（不再带多余下划线）；超长标题截断时保持时间戳在最前、短哈希位于末尾。

---

## v2.9.0 (2026-12-28)

对应合并：PR #7（`9daf815`）

### 交互流程优化
- **移除自动读取剪贴板**：删除 `clipboard_windows.go` 与 `clipboard_other.go` 及 `readClipboardLinks`，用户自行粘贴链接或拖入文件，菜单更简洁直接。
- **主菜单精简为 `1. 下载` / `2. 登录`**：
  - `1`：进入下载模式；
  - `2`：登录钉钉（登录成功后自动刷新主界面状态为 `已登录`）；
  - `3`：打开保存目录；
  - `4`：修改保存目录；
  - `0`：退出程序。
- **启动自动检查登录状态**：状态栏改为清晰的 3 行布局，逐行展示 `登录状态`、`FFmpeg` 和 `保存目录`，未登录时明确提示「请先输入 2 登录」。
- **两步确认下载模式**：在主菜单输入 `1` 后才可粘贴回放链接或拖入 `.txt` 文件；拖入文件会明确显示 `已拖入: <路径>（共 N 条链接...）`，只有再按一次**回车**才会开始下载；输入 `0` 取消并返回主菜单；在主菜单误粘贴链接/拖入文件时会提示先输入 `1`。

### 缺陷修复与细节改进
- **空 `LV_PC_SESSION` Cookie 校验**：`checkCookiesValid` 与 `getLiveRoomPublicInfo` 现在同时拒绝空字符串或仅空白的 `LV_PC_SESSION`，避免启动时误判为已登录。
- **文件名控制字符清理一致性**：提取 `replaceControlAndInvalidChars` 并在 `videoName` 与 `sanitizeFileName` 复用，修复带发布时间的标题含控制字符时与视频列表文件名不一致的问题。
- **误拖文件夹提示**：在下载模式拖入文件夹时，给出明确提示并引导返回主菜单选择 `4` 修改保存目录。

---

## v2.8.0 (2026-12-28)

对应合并：PR #5（`76c2da6`）

### 交互体验大幅简化
- **极简数字菜单（`1`–`4` / `0`）**：移除繁琐的十余个英文内置命令，交互界面改为直观的纯数字菜单：
  - `1`：读取剪贴板链接并立即开始下载（添加链接过程中输入 `1` 则追加到待下载列表）；
  - `2`：重新登录钉钉；
  - `3`：打开保存目录；
  - `4`：修改保存目录（支持直接拖入文件夹并保存到 `config.json`）；
  - `0`：退出程序（添加链接过程中输入 `0` 清空待下载列表）。
- **状态栏精简为单行**：只展示保存目录、登录状态和 FFmpeg 状态，界面更清爽。
- **失败后上下文数字引导**：仅在批次存在失败项时提示输入 `1` 立即重试或 `2` 导出到 `failed_urls.txt`（直接回车返回主菜单）。
- **Windows 剪贴板占用重试**：`clipboard_windows.go` 对 `OpenClipboard` 增加最多 5 次、20ms 间隔的重试，降低刚复制完就被其他软件短暂占用导致失败的概率。
- **缺 FFmpeg 提示优化**：区分交互模式与拖放图标模式，给出更准确的引导文案。

> 进阶参数（如 `-thread`、`-overwrite`）仍可通过命令行参数或 `config.json` 调整。

---

## v2.7.0 (2026-12-22)

对应合并：PR #3（`b3b5ad6`）

### 稳定性与底层加固
- **原子 MP4 转换**：`ffmpeg` 先输出至 `tempDir`，转换成功后再通过 `moveFileAtomically` 原子移动到保存目录（跨分区自动回退为 `.part` + `sync` + `rename`），防止中断留下残缺 `.mp4` 被误跳过。
- **Windows 文件名兼容**：`sanitizeFileName` 过滤控制字符、裁剪末尾空格和点（`.`），并自动转义 Windows 保留设备名（`CON`、`PRN`、`AUX`、`NUL`、`COM1`–`COM9`、`LPT1`–`LPT9`）。
- **M3U8 解析与解密加固**：
  - `parseLines` 兼容首行 UTF-8 BOM，并修复末尾 `#EXT-X-STREAM-INF:` 缺失 URI 时的越界 panic；
  - `AES128Decrypt` / `AES128Encrypt` 支持 RFC 8216 `0x...` 十六进制 IV（含奇数长度补零与左补齐），并校验密文长度与 PKCS5 填充边界；
  - `ResolveURL` 改用标准库 `url.ResolveReference`，兼容带签名 query 参数的 CDN 链接；
  - 分片下载失败增加有界退避重试（`200ms → 1s`），降低弱网抖动导致的整片失败率；
  - `M3u8Down` 通过 `LastError()` 透传底层真实下载错误（如 HTTP 状态码、超时）；
  - `getLiveRoomPublicInfo` 使用 `url.Values` 对 `roomId` / `liveUuid` 做 URL 编码。

### Windows 体验升级
- **进度条实时速度与 ETA**：新增 `UpdateWithBytes`，实时显示百分比、`[完成/总数]`、下载速率与预计剩余时间。
- **一键读取剪贴板（`v` / `paste`）**：Windows 通过原生 `user32.dll` 零外部依赖读取剪贴板（支持多行链接），macOS / Linux 回退调用 `pbpaste` / `wl-paste` / `xclip` / `xsel`。
- **FFmpeg 一键自动安装**：缺少 FFmpeg 时交互式询问自动安装（Windows 优先调用 `winget`，失败或无 `winget` 时自动下载便携版 `ffmpeg.exe` 到程序同目录），也支持手动输入 `install-ffmpeg`。
- **新内置命令**：
  - `overwrite`（支持 `on` / `off`）：随时切换跳过或强制覆盖已存在的同名 `.mp4`；
  - `savefail [文件]`：导出上一批失败链接到 `failed_urls.txt`。
- **版本展示与发版优化**：启动横幅直接显示版本号；`.github/workflows/release.yml` 增加 `workflow_dispatch` 支持网页端手动输入版本号发版；`README.md` 仓库链接更新为 `inchme/GoDingtalk`。

### 测试
- 补充 UTF-8 BOM M3U8、截断 `EXT-X-STREAM-INF`、HLS 十六进制 IV 与异常填充、签名 CDN `ResolveURL`、速度/ETA 格式化、Windows 文件名边界、原子移动、FFmpeg ZIP 解压下载、剪贴板/覆盖/导出/自动安装交互命令与错误透传单元测试。

---

## v2.6.0 (2026-12-22)

对应合并：PR #1（`2fb5da9`）、PR #2（`525e7d3`）

### 新增功能与交互优化
- **交互式下载窗口（无需 PowerShell）**：双击 `GoDingtalk.exe` 不再闪退，直接进入交互窗口；支持单条或多条链接粘贴（自动从钉钉分享文案提取 URL），按一次空回车开始下载。
- **拖入文件批量下载**：支持一次拖入一个或多个 `urls.txt` 到窗口，或直接拖到 `GoDingtalk.exe` 图标上批量下载（兼容引号、PowerShell `& '...'` 前缀、UTF-8 BOM 与 Windows 反斜杠路径）。
- **批量去重与断点续批**：自动去除重复链接；默认跳过目录中已存在的同名非空 `.mp4`（CLI 新增 `-overwrite` 强制覆盖，跳过项仍写入视频列表且不算失败）。
- **登录过期自动续登**：批量下载途中遇到登录过期时，交互式提示是否立即重新登录并继续当前与剩余链接（共享 `bufio.Scanner` 避免丢失缓冲区输入）。
- **内置常用命令**：`login`、`retry`（仅重试失败链接）、`open`（在文件管理器打开保存目录）、`dir [路径]`（校验已有文件并持久化）、`thread [数量]`（持久化）、`status`、`help`、`c`、`q`；多批任务连续递增 `videoList`（`.dpl`）编号。

### Windows 适配与稳定性修复
- **Windows 控制台适配**：`console_windows.go` 检测独立控制台窗口（出错或完成时暂停等待回车）、启用 ANSI 虚拟终端颜色进度条，并设置窗口标题为 `GoDingtalk`。
- **浏览器与 FFmpeg 查找增强**：Windows 未安装 Chrome 时自动回退使用系统自带的 **Microsoft Edge**（并修正启动日志）；`findFFmpeg` 增加 `C:\ffmpeg\bin\ffmpeg.exe` 和 WinGet Links 常见路径回退。
- **目录与信号清理**：自动创建不存在的保存目录与 `CookiesFile` 父目录；独立控制台模式下相对保存目录基于程序所在目录解析；监听 `SIGINT` / `SIGTERM` 清理活跃 `.videoTemp*` 临时目录。
- **下载器并发与进度条修复（`M3u8Downloader`）**：
  - `publishDownloadTask` 监听 `stopChan`，修复分片 > 50 且提前失败时的 goroutine 泄漏；
  - 仅在开启进度条时创建 `successChan` 并等待进度条协程结束，修复无消费者死锁与打印错位；
  - `SaveAsTsFileAndMergeEncryption` 检查 `Write` / `Close` 错误并 `defer` 重置缓冲区；
  - `reFind` 增加越界保护，`SetUrl` 安全处理不含 `/` 的 URL；
  - 进度条 `Update` 改为单调递增且按固定 50 宽渲染，稳定到达 `100.00%`。
- **构建与环境**：`build.sh` 开启 `set -euo pipefail` 并通过 `-X main.Version=${VERSION}` 注入版本号；新增 `.agents/environment.json` 用于云端开发环境自动配置；补充全套回归单元测试。

---

## 原版基线 (`NAXG/GoDingtalk` @ `4ea8462`)

此前全部功能与提交历史均继承自原作者项目 **[NAXG/GoDingtalk](https://github.com/NAXG/GoDingtalk)**（包括多线程 M3U8 下载与解密、Chrome 登录获取 Cookies、命令行批量下载、`config.json` 配置、视频列表导出、从程序目录查找 `ffmpeg`、登录过期提示以及文件名附加直播发布时间等）。
