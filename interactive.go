package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

var urlExtractRegex = regexp.MustCompile("https?://[^\\s\"'<>`\u3000，。；！？、（）【】《》“”‘’]+")

func stripBOM(s string) string {
	return strings.TrimPrefix(s, "\ufeff")
}

// cleanDroppedPath normalizes file or directory paths dragged into a console
// window (outer quotes, PowerShell "& '...'" prefix, UTF-8 BOM, WSL paths).
func cleanDroppedPath(raw string) string {
	s := strings.TrimSpace(stripBOM(raw))
	if strings.HasPrefix(s, "& ") {
		s = strings.TrimSpace(s[2:])
	}
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			s = strings.TrimSpace(s[1 : len(s)-1])
		}
	}
	return normalizePathForRuntime(s)
}

// splitDroppedTokens splits a line containing one or more dragged file paths
// or URLs without treating Windows backslashes as escape characters.
func splitDroppedTokens(raw string) []string {
	s := strings.TrimSpace(stripBOM(raw))
	if s == "" {
		return nil
	}
	// Preserve manually typed unquoted paths containing spaces if they exist.
	candidate := cleanDroppedPath(s)
	if candidate != "" {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return []string{s}
		}
	}

	var tokens []string
	var cur strings.Builder
	var quote byte
	flush := func() {
		if cur.Len() > 0 {
			tok := cur.String()
			cur.Reset()
			if tok != "&" {
				tokens = append(tokens, tok)
			}
		}
	}

	for i := 0; i < len(s); i++ {
		ch := s[i]
		if quote != 0 {
			cur.WriteByte(ch)
			if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			quote = ch
			cur.WriteByte(ch)
			continue
		}
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			flush()
			continue
		}
		cur.WriteByte(ch)
	}
	flush()
	return tokens
}

func extractURLsFromLine(line string) []string {
	matches := urlExtractRegex.FindAllString(stripBOM(line), -1)
	if len(matches) == 0 {
		return nil
	}
	urls := make([]string, 0, len(matches))
	for _, m := range matches {
		cleaned := strings.TrimRight(m, ",;.)]")
		if cleaned != "" {
			urls = append(urls, cleaned)
		}
	}
	return urls
}

func dedupeURLs(urls []string) ([]string, int) {
	if len(urls) == 0 {
		return nil, 0
	}
	seen := make(map[string]struct{}, len(urls))
	unique := make([]string, 0, len(urls))
	dupCount := 0
	for _, u := range urls {
		if _, ok := seen[u]; ok {
			dupCount++
			continue
		}
		seen[u] = struct{}{}
		unique = append(unique, u)
	}
	return unique, dupCount
}

func readURLsFromFile(filePath string) ([]string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("打开文件时出错: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	var urls []string
	for scanner.Scan() {
		line := strings.TrimSpace(stripBOM(scanner.Text()))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if extracted := extractURLsFromLine(line); len(extracted) > 0 {
			urls = append(urls, extracted...)
		} else {
			urls = append(urls, line)
		}
	}
	if err := scanner.Err(); err != nil {
		return urls, fmt.Errorf("读取文件时出错: %w", err)
	}
	return urls, nil
}

func resolveInputToken(raw string) (urls []string, sourceFile string, err error) {
	candidate := cleanDroppedPath(raw)
	if candidate != "" {
		if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
			urls, readErr := readURLsFromFile(candidate)
			return urls, candidate, readErr
		}
	}
	if extracted := extractURLsFromLine(raw); len(extracted) > 0 {
		return extracted, "", nil
	}
	return nil, "", fmt.Errorf("未识别的输入（不是有效的回放链接或存在的本地文件）: %s", strings.TrimSpace(raw))
}

func resolveInputLine(raw string) (urls []string, sourceFiles []string, err error) {
	tokens := splitDroppedTokens(raw)
	if len(tokens) > 1 {
		var combinedURLs []string
		var combinedFiles []string
		allValid := true
		for _, tok := range tokens {
			tokURLs, src, tokErr := resolveInputToken(tok)
			if tokErr != nil {
				allValid = false
				break
			}
			if src != "" {
				combinedFiles = append(combinedFiles, src)
			}
			combinedURLs = append(combinedURLs, tokURLs...)
		}
		if allValid {
			return combinedURLs, combinedFiles, nil
		}
	}

	tokURLs, src, tokErr := resolveInputToken(raw)
	if tokErr != nil {
		return nil, nil, tokErr
	}
	if src != "" {
		return tokURLs, []string{src}, nil
	}
	return tokURLs, nil, nil
}

func resolveBatchArgs(args []string) ([]string, error) {
	var allURLs []string
	for _, arg := range args {
		urls, sourceFile, err := resolveInputToken(arg)
		if err != nil {
			return nil, err
		}
		if sourceFile != "" && len(urls) == 0 {
			return nil, fmt.Errorf("文件 %s 中未找到有效链接", sourceFile)
		}
		allURLs = append(allURLs, urls...)
	}
	unique, _ := dedupeURLs(allURLs)
	return unique, nil
}

func displayAbsPath(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

func resolveInteractiveSaveDir(saveDir string, ownConsole bool, exePathFn func() (string, error)) string {
	if ownConsole && !filepath.IsAbs(saveDir) {
		if exePath, err := exePathFn(); err == nil {
			saveDir = filepath.Join(filepath.Dir(exePath), saveDir)
		}
	}
	return filepath.Clean(saveDir) + string(filepath.Separator)
}

func openDirectory(dir string) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("创建保存目录失败: %w", err)
	}
	abs := displayAbsPath(dir)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer", abs)
	case "darwin":
		cmd = exec.Command("open", abs)
	default:
		cmd = exec.Command("xdg-open", abs)
	}
	return cmd.Start()
}

func isAuthError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "重新登录") || strings.Contains(msg, "-login") || strings.Contains(msg, "LV_PC_SESSION")
}

func waitForExit(in io.Reader, out io.Writer) {
	fmt.Fprint(out, "\n按回车键退出...")
	_, _ = bufio.NewReader(in).ReadString('\n')
}

// InteractiveSession manages interactive link input, drag-and-drop batch
// downloads, retries, and persistent settings without requiring a shell.
type InteractiveSession struct {
	in             io.Reader
	out            io.Writer
	config         *Config
	configPath     string
	saveDir        string
	thread         int
	videoListFile  string
	fileExt        string
	ownConsole     bool
	interactive    bool
	totalProcessed int
	scanner        *bufio.Scanner
	lastFailedURLs []string
	videoListReady bool

	checkCookies      func(string) bool
	loginFunc         func(*Config) error
	findFFmpegFunc    func() (string, error)
	installFFmpegFunc func(io.Writer) error
	readClipboardFunc func() (string, error)
	openDirFunc       func(string) error
	processURLFunc    func(urlStr, saveDir string, thread int, config *Config, videoListFile, fileExt string, processedCount int) (string, time.Time, error)
}

func newInteractiveSession(in io.Reader, out io.Writer, config *Config, configPath, saveDir string, thread int, videoListFile, fileExt string, ownConsole bool) *InteractiveSession {
	return &InteractiveSession{
		in:                in,
		out:               out,
		config:            config,
		configPath:        configPath,
		saveDir:           saveDir,
		thread:            thread,
		videoListFile:     videoListFile,
		fileExt:           fileExt,
		ownConsole:        ownConsole,
		checkCookies:      checkCookiesValid,
		loginFunc:         startChrome,
		findFFmpegFunc:    findFFmpeg,
		installFFmpegFunc: installFFmpegInteractive,
		readClipboardFunc: readClipboard,
		openDirFunc:       openDirectory,
		processURLFunc:    processURL,
	}
}

func (s *InteractiveSession) ensureScanner() *bufio.Scanner {
	if s.scanner == nil {
		s.scanner = bufio.NewScanner(s.in)
		s.scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	}
	return s.scanner
}

func (s *InteractiveSession) printStatus() {
	fmt.Fprintln(s.out, "------------------------------------------------------------")
	fmt.Fprintf(s.out, "保存目录: %s\n", displayAbsPath(s.saveDir))
	fmt.Fprintf(s.out, "下载线程: %d\n", s.thread)
	if overwriteExisting {
		fmt.Fprintln(s.out, "同名覆盖: 是（强制重新下载并覆盖）")
	} else {
		fmt.Fprintln(s.out, "同名覆盖: 否（自动跳过已存在视频）")
	}
	if s.checkCookies(s.config.CookiesFile) {
		fmt.Fprintln(s.out, "登录状态: 已登录")
	} else {
		fmt.Fprintln(s.out, "登录状态: 未登录（下载时将自动打开浏览器登录）")
	}
	if ffmpegPath, err := s.findFFmpegFunc(); err == nil {
		fmt.Fprintf(s.out, "FFmpeg  : 已就绪 (%s)\n", ffmpegPath)
	} else {
		fmt.Fprintln(s.out, "FFmpeg  : 未找到（可输入 install-ffmpeg 自动安装，或放 ffmpeg.exe 到程序同目录）")
	}
	fmt.Fprintln(s.out, "------------------------------------------------------------")
}

func (s *InteractiveSession) printHelp() {
	fmt.Fprintln(s.out, "使用说明:")
	fmt.Fprintln(s.out, "  • 单条下载: 粘贴 1 条回放链接，回车后再按一次空回车开始下载")
	fmt.Fprintln(s.out, "  • 批量下载: 每行粘贴 1 条链接，全部粘贴完后按一次空回车开始下载（自动去重并跳过已下载的同名 mp4）")
	fmt.Fprintln(s.out, "  • 文件批量: 直接把一个或多个 urls.txt 拖入此窗口（或拖到程序图标上）")
	fmt.Fprintln(s.out, "常用命令:")
	fmt.Fprintln(s.out, "  v / paste      直接读取剪贴板中的链接（支持多行）")
	fmt.Fprintln(s.out, "  login          重新打开浏览器登录钉钉并更新 Cookies")
	fmt.Fprintln(s.out, "  retry          重试上一批失败的链接")
	fmt.Fprintln(s.out, "  savefail [文件] 导出上一批失败的链接到 failed_urls.txt")
	fmt.Fprintln(s.out, "  overwrite      切换是否覆盖已存在的同名 mp4（默认自动跳过）")
	fmt.Fprintln(s.out, "  install-ffmpeg 自动安装或下载 FFmpeg（Windows 支持 winget / 便携版）")
	fmt.Fprintln(s.out, "  open           在文件管理器中打开当前保存目录")
	fmt.Fprintln(s.out, "  dir [路径]     查看或修改视频保存目录（可直接拖入文件夹）")
	fmt.Fprintln(s.out, "  thread [数量]  查看或修改下载线程数 (1-100)")
	fmt.Fprintln(s.out, "  status         查看当前环境与配置状态")
	fmt.Fprintln(s.out, "  help           显示此帮助")
	fmt.Fprintln(s.out, "  c              清空当前待下载列表（添加链接时生效）")
	fmt.Fprintln(s.out, "  q              退出程序")
}

func (s *InteractiveSession) downloadBatch(urls []string) (int, []string) {
	queue, dupCount := dedupeURLs(urls)
	if len(queue) == 0 {
		return 0, nil
	}
	if dupCount > 0 {
		fmt.Fprintf(s.out, "\n已自动去重 %d 条重复链接\n", dupCount)
	}

	if !s.checkCookies(s.config.CookiesFile) {
		fmt.Fprintln(s.out, "\nCookies 无效或不存在，正在打开浏览器登录...")
		if err := s.loginFunc(s.config); err != nil {
			fmt.Fprintf(s.out, "错误: 获取 Cookies 失败: %v\n", err)
			s.lastFailedURLs = queue
			return 0, queue
		}
	}

	if _, err := s.findFFmpegFunc(); err != nil {
		fmt.Fprintf(s.out, "\n错误: %v\n", err)
		if s.interactive {
			fmt.Fprint(s.out, "是否现在尝试自动安装/下载 FFmpeg？(Y/n) > ")
			scanner := s.ensureScanner()
			if scanner.Scan() {
				answer := strings.ToLower(strings.TrimSpace(scanner.Text()))
				if answer == "" || answer == "y" || answer == "yes" {
					if installErr := s.installFFmpegFunc(s.out); installErr != nil {
						fmt.Fprintf(s.out, "错误: 自动安装 FFmpeg 失败: %v\n", installErr)
					} else if _, checkErr := s.findFFmpegFunc(); checkErr == nil {
						fmt.Fprintln(s.out, "FFmpeg 已就绪，继续开始下载...")
						goto ffmpegReady
					} else {
						fmt.Fprintf(s.out, "错误: %v\n", checkErr)
					}
				}
			}
		}
		fmt.Fprintln(s.out, "提示: 放好 ffmpeg.exe（或输入 install-ffmpeg）后可直接输入 retry 重试")
		s.lastFailedURLs = queue
		return 0, queue
	}

ffmpegReady:
	if s.videoListFile != "" && !s.videoListReady {
		if err := createVideoListFile(s.videoListFile, s.fileExt); err != nil {
			fmt.Fprintf(s.out, "\n警告: 创建视频列表文件失败: %v\n", err)
		} else {
			fmt.Fprintf(s.out, "视频列表文件已创建: %s (格式: %s)\n", s.videoListFile, s.fileExt)
			s.videoListReady = true
		}
	}

	succeeded := 0
	skipped := 0
	var failedURLs []string
	var failedReasons []string
	needRelogin := false
	reloggedInBatch := false

	for i := 0; i < len(queue); i++ {
		urlStr := queue[i]
		s.totalProcessed++
		fmt.Fprintf(s.out, "\n[%d/%d] 处理 URL: %s\n", i+1, len(queue), urlStr)
		_, _, err := s.processURLFunc(urlStr, s.saveDir, s.thread, s.config, s.videoListFile, s.fileExt, s.totalProcessed)
		if errors.Is(err, errVideoAlreadyExists) {
			skipped++
			continue
		}
		if err != nil {
			if isAuthError(err) && s.interactive && !reloggedInBatch {
				reloggedInBatch = true
				fmt.Fprint(s.out, "检测到登录可能已过期，是否立即重新登录并继续当前及剩余链接？(Y/n) > ")
				scanner := s.ensureScanner()
				if scanner.Scan() {
					answer := strings.ToLower(strings.TrimSpace(scanner.Text()))
					if answer == "" || answer == "y" || answer == "yes" {
						if loginErr := s.loginFunc(s.config); loginErr == nil {
							fmt.Fprintln(s.out, "重新登录成功，正在重试当前链接...")
							s.totalProcessed--
							i--
							continue
						} else {
							fmt.Fprintf(s.out, "错误: 重新登录失败: %v\n", loginErr)
						}
					}
				}
			}
			fmt.Fprintf(s.out, "失败: %v\n", err)
			failedURLs = append(failedURLs, urlStr)
			failedReasons = append(failedReasons, err.Error())
			if isAuthError(err) {
				needRelogin = true
			}
		} else {
			succeeded++
		}
	}

	s.lastFailedURLs = failedURLs

	fmt.Fprintln(s.out, "\n==================== 下载汇总 ====================")
	if skipped > 0 {
		fmt.Fprintf(s.out, "成功: %d / %d  跳过: %d  失败: %d\n", succeeded, len(queue), skipped, len(failedURLs))
	} else {
		fmt.Fprintf(s.out, "成功: %d / %d  失败: %d\n", succeeded, len(queue), len(failedURLs))
	}
	fmt.Fprintf(s.out, "保存目录: %s\n", displayAbsPath(s.saveDir))
	if len(failedURLs) > 0 {
		fmt.Fprintln(s.out, "失败链接:")
		for i, u := range failedURLs {
			fmt.Fprintf(s.out, "  %d. %s\n     原因: %s\n", i+1, u, failedReasons[i])
		}
		if needRelogin {
			fmt.Fprintln(s.out, "提示: 检测到登录可能已过期，请先输入 login 重新登录，再输入 retry 重试，或输入 savefail 导出失败链接到文件。")
		} else {
			fmt.Fprintln(s.out, "提示: 输入 retry 重试，或输入 savefail 导出失败链接到文件。")
		}
	}
	fmt.Fprintln(s.out, "==================================================")

	return succeeded, failedURLs
}

func (s *InteractiveSession) saveConfigQuietly() {
	if s.configPath == "" {
		return
	}
	if err := SaveConfig(s.configPath, s.config); err != nil {
		fmt.Fprintf(s.out, "警告: 保存配置到 %s 失败: %v\n", s.configPath, err)
	}
}

func (s *InteractiveSession) saveFailedURLs(rawPath string) {
	if len(s.lastFailedURLs) == 0 {
		fmt.Fprintln(s.out, "当前没有失败的链接可导出。")
		return
	}
	target := cleanDroppedPath(rawPath)
	if target == "" {
		target = "failed_urls.txt"
	}
	if s.ownConsole && !filepath.IsAbs(target) {
		if exePath, err := executablePath(); err == nil {
			target = filepath.Join(filepath.Dir(exePath), target)
		}
	}
	if dir := filepath.Dir(target); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			fmt.Fprintf(s.out, "错误: 创建导出目录失败: %v\n", err)
			return
		}
	}
	content := strings.Join(s.lastFailedURLs, "\n") + "\n"
	if err := os.WriteFile(target, []byte(content), 0644); err != nil {
		fmt.Fprintf(s.out, "错误: 导出失败链接失败: %v\n", err)
		return
	}
	fmt.Fprintf(s.out, "已导出 %d 条失败链接到: %s\n", len(s.lastFailedURLs), displayAbsPath(target))
}

func (s *InteractiveSession) pasteFromClipboard(pending []string) []string {
	text, err := s.readClipboardFunc()
	if err != nil {
		fmt.Fprintf(s.out, "错误: 读取剪贴板失败: %v\n", err)
		return pending
	}
	var found []string
	for _, rawLine := range strings.Split(text, "\n") {
		line := strings.TrimSpace(stripBOM(rawLine))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		urls, _, lineErr := resolveInputLine(line)
		if lineErr != nil {
			continue
		}
		found = append(found, urls...)
	}
	if len(found) == 0 {
		fmt.Fprintln(s.out, "提示: 剪贴板中未找到有效回放链接或文件。")
		return pending
	}
	var added, dups int
	pending, added, dups = appendUniquePending(pending, found)
	dupNote := ""
	if dups > 0 {
		dupNote = fmt.Sprintf("，已自动去重 %d 条", dups)
	}
	fmt.Fprintf(s.out, "已从剪贴板读取 %d 条链接（当前共 %d 条%s，按回车开始下载）\n", added, len(pending), dupNote)
	return pending
}

func (s *InteractiveSession) updateSaveDir(raw string, scanner *bufio.Scanner) {
	input := strings.TrimSpace(raw)
	if input == "" {
		fmt.Fprint(s.out, "请输入新的保存目录（可直接拖入文件夹，留空取消）> ")
		if !scanner.Scan() {
			return
		}
		input = strings.TrimSpace(scanner.Text())
	}
	cleaned := cleanDroppedPath(input)
	if cleaned == "" {
		fmt.Fprintln(s.out, "已取消修改保存目录。")
		return
	}
	normalized := resolveInteractiveSaveDir(cleaned, s.ownConsole, executablePath)
	if info, err := os.Stat(strings.TrimSuffix(normalized, string(filepath.Separator))); err == nil && !info.IsDir() {
		fmt.Fprintf(s.out, "错误: 路径 %s 是一个文件，请输入文件夹路径。\n", displayAbsPath(cleaned))
		return
	}
	s.saveDir = normalized
	s.config.SaveDirectory = normalized
	s.saveConfigQuietly()
	fmt.Fprintf(s.out, "保存目录已更新为: %s\n", displayAbsPath(s.saveDir))
}

func (s *InteractiveSession) updateThread(raw string, scanner *bufio.Scanner) {
	input := strings.TrimSpace(raw)
	if input == "" {
		fmt.Fprint(s.out, "请输入下载线程数 (1-100，留空取消) > ")
		if !scanner.Scan() {
			return
		}
		input = strings.TrimSpace(scanner.Text())
	}
	if input == "" {
		fmt.Fprintln(s.out, "已取消修改线程数。")
		return
	}
	n, err := strconv.Atoi(input)
	if err != nil || n < 1 || n > 100 {
		fmt.Fprintln(s.out, "错误: 线程数必须是 1-100 之间的整数。")
		return
	}
	s.thread = n
	s.config.ThreadCount = n
	s.saveConfigQuietly()
	fmt.Fprintf(s.out, "下载线程数已更新为: %d\n", s.thread)
}

func appendUniquePending(pending, incoming []string) ([]string, int, int) {
	seen := make(map[string]struct{}, len(pending)+len(incoming))
	for _, u := range pending {
		seen[u] = struct{}{}
	}
	added := 0
	dups := 0
	for _, u := range incoming {
		if _, ok := seen[u]; ok {
			dups++
			continue
		}
		seen[u] = struct{}{}
		pending = append(pending, u)
		added++
	}
	return pending, added, dups
}

func (s *InteractiveSession) Run() {
	s.interactive = true
	defer func() { s.interactive = false }()

	fmt.Fprintln(s.out, "\n交互式下载模式（支持单条/多条链接批量下载、拖入 txt 文件）")
	s.printStatus()
	s.printHelp()

	scanner := s.ensureScanner()

	var pending []string
	for {
		if len(pending) == 0 {
			fmt.Fprint(s.out, "\n请输入链接 / 拖入 txt 文件 / 命令 > ")
		} else {
			fmt.Fprintf(s.out, "继续输入链接 (已添加 %d 条，直接按回车开始下载，输入 c 清空) > ", len(pending))
		}

		if !scanner.Scan() {
			break
		}

		trimmed := strings.TrimSpace(stripBOM(scanner.Text()))
		if trimmed == "" {
			if len(pending) > 0 {
				s.downloadBatch(pending)
				pending = nil
			}
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			continue
		}

		lower := strings.ToLower(trimmed)
		if lower == "q" || lower == "quit" || lower == "exit" {
			fmt.Fprintln(s.out, "再见！")
			return
		}

		if lower == "v" || lower == "paste" {
			pending = s.pasteFromClipboard(pending)
			continue
		}

		if len(pending) > 0 && (lower == "c" || lower == "clear" || lower == "cancel") {
			pending = nil
			fmt.Fprintln(s.out, "已清空待下载列表。")
			continue
		}

		if len(pending) == 0 {
			switch {
			case lower == "help" || lower == "?":
				s.printHelp()
				continue
			case lower == "status":
				s.printStatus()
				continue
			case lower == "overwrite" || strings.HasPrefix(lower, "overwrite "):
				arg := ""
				if len(trimmed) > len("overwrite") {
					arg = strings.ToLower(strings.TrimSpace(trimmed[len("overwrite"):]))
				}
				switch arg {
				case "":
					overwriteExisting = !overwriteExisting
				case "on", "true", "1", "yes":
					overwriteExisting = true
				case "off", "false", "0", "no":
					overwriteExisting = false
				default:
					fmt.Fprintln(s.out, "提示: 用法为 overwrite 或 overwrite on / overwrite off")
					continue
				}
				if overwriteExisting {
					fmt.Fprintln(s.out, "同名覆盖已开启（将强制重新下载并覆盖已有 mp4）。")
				} else {
					fmt.Fprintln(s.out, "同名覆盖已关闭（将自动跳过已有非空 mp4）。")
				}
				continue
			case lower == "savefail" || strings.HasPrefix(lower, "savefail "):
				arg := ""
				if len(trimmed) > len("savefail") {
					arg = strings.TrimSpace(trimmed[len("savefail"):])
				}
				s.saveFailedURLs(arg)
				continue
			case lower == "install-ffmpeg" || lower == "ffmpeg":
				if err := s.installFFmpegFunc(s.out); err != nil {
					fmt.Fprintf(s.out, "错误: 安装 FFmpeg 失败: %v\n", err)
				} else if ffmpegPath, err := s.findFFmpegFunc(); err == nil {
					fmt.Fprintf(s.out, "FFmpeg 已就绪: %s\n", ffmpegPath)
				}
				continue
			case lower == "open":
				if err := s.openDirFunc(s.saveDir); err != nil {
					fmt.Fprintf(s.out, "错误: 打开保存目录失败: %v\n", err)
				} else {
					fmt.Fprintf(s.out, "已打开保存目录: %s\n", displayAbsPath(s.saveDir))
				}
				continue
			case lower == "login":
				if err := s.loginFunc(s.config); err != nil {
					fmt.Fprintf(s.out, "错误: 获取 Cookies 失败: %v\n", err)
				} else {
					fmt.Fprintln(s.out, "登录成功，Cookies 已更新！")
				}
				continue
			case lower == "retry":
				if len(s.lastFailedURLs) == 0 {
					fmt.Fprintln(s.out, "当前没有需要重试的失败链接。")
				} else {
					s.downloadBatch(s.lastFailedURLs)
				}
				continue
			case lower == "dir" || strings.HasPrefix(lower, "dir "):
				arg := ""
				if len(trimmed) > 3 {
					arg = trimmed[4:]
				}
				s.updateSaveDir(arg, scanner)
				continue
			case lower == "thread" || strings.HasPrefix(lower, "thread "):
				arg := ""
				if len(trimmed) > 6 {
					arg = trimmed[7:]
				}
				s.updateThread(arg, scanner)
				continue
			}
		}

		urls, sourceFiles, err := resolveInputLine(trimmed)
		if err != nil {
			fmt.Fprintf(s.out, "提示: %v\n", err)
			continue
		}
		if len(sourceFiles) > 0 && len(urls) == 0 {
			fmt.Fprintf(s.out, "警告: 文件 %s 中未找到有效链接。\n", strings.Join(sourceFiles, ", "))
			continue
		}
		var added, dups int
		pending, added, dups = appendUniquePending(pending, urls)
		dupNote := ""
		if dups > 0 {
			dupNote = fmt.Sprintf("，已自动去重 %d 条", dups)
		}
		switch len(sourceFiles) {
		case 0:
			fmt.Fprintf(s.out, "已添加 %d 条链接（当前共 %d 条%s，可继续粘贴或直接按回车开始下载）\n", added, len(pending), dupNote)
		case 1:
			fmt.Fprintf(s.out, "已从 %s 读取 %d 条链接（当前共 %d 条%s，按回车开始下载）\n", sourceFiles[0], added, len(pending), dupNote)
		default:
			fmt.Fprintf(s.out, "已从 %d 个文件读取 %d 条链接（当前共 %d 条%s，按回车开始下载）\n", len(sourceFiles), added, len(pending), dupNote)
		}
	}

	if err := scanner.Err(); err != nil {
		fmt.Fprintf(s.out, "\n读取输入时出错: %v\n", err)
	}
	if len(pending) > 0 {
		s.downloadBatch(pending)
	}
}
