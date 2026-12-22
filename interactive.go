package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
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
	return allURLs, nil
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
	lastFailedURLs []string
	videoListReady bool

	checkCookies   func(string) bool
	loginFunc      func(*Config) error
	findFFmpegFunc func() (string, error)
	processURLFunc func(urlStr, saveDir string, thread int, config *Config, videoListFile, fileExt string, processedCount int) (string, time.Time, error)
}

func newInteractiveSession(in io.Reader, out io.Writer, config *Config, configPath, saveDir string, thread int, videoListFile, fileExt string) *InteractiveSession {
	return &InteractiveSession{
		in:             in,
		out:            out,
		config:         config,
		configPath:     configPath,
		saveDir:        saveDir,
		thread:         thread,
		videoListFile:  videoListFile,
		fileExt:        fileExt,
		checkCookies:   checkCookiesValid,
		loginFunc:      startChrome,
		findFFmpegFunc: findFFmpeg,
		processURLFunc: processURL,
	}
}

func (s *InteractiveSession) printStatus() {
	fmt.Fprintln(s.out, "------------------------------------------------------------")
	fmt.Fprintf(s.out, "保存目录: %s\n", displayAbsPath(s.saveDir))
	fmt.Fprintf(s.out, "下载线程: %d\n", s.thread)
	if s.checkCookies(s.config.CookiesFile) {
		fmt.Fprintln(s.out, "登录状态: 已登录")
	} else {
		fmt.Fprintln(s.out, "登录状态: 未登录（下载时将自动打开浏览器登录）")
	}
	if ffmpegPath, err := s.findFFmpegFunc(); err == nil {
		fmt.Fprintf(s.out, "FFmpeg  : 已就绪 (%s)\n", ffmpegPath)
	} else {
		fmt.Fprintln(s.out, "FFmpeg  : 未找到（请安装 FFmpeg 或将 ffmpeg.exe 放到本程序同目录）")
	}
	fmt.Fprintln(s.out, "------------------------------------------------------------")
}

func (s *InteractiveSession) printHelp() {
	fmt.Fprintln(s.out, "使用说明:")
	fmt.Fprintln(s.out, "  • 单条下载: 粘贴 1 条回放链接，回车后再按一次空回车开始下载")
	fmt.Fprintln(s.out, "  • 批量下载: 每行粘贴 1 条链接，全部粘贴完后按一次空回车开始下载")
	fmt.Fprintln(s.out, "  • 文件批量: 直接把 urls.txt 拖入此窗口（或拖到程序图标上）")
	fmt.Fprintln(s.out, "常用命令:")
	fmt.Fprintln(s.out, "  login         重新打开浏览器登录钉钉并更新 Cookies")
	fmt.Fprintln(s.out, "  retry         重试上一批失败的链接")
	fmt.Fprintln(s.out, "  dir [路径]    查看或修改视频保存目录（可直接拖入文件夹）")
	fmt.Fprintln(s.out, "  thread [数量] 查看或修改下载线程数 (1-100)")
	fmt.Fprintln(s.out, "  status        查看当前环境与配置状态")
	fmt.Fprintln(s.out, "  help          显示此帮助")
	fmt.Fprintln(s.out, "  c             清空当前待下载列表（添加链接时生效）")
	fmt.Fprintln(s.out, "  q             退出程序")
}

func (s *InteractiveSession) downloadBatch(urls []string) (int, []string) {
	queue := append([]string(nil), urls...)
	if len(queue) == 0 {
		return 0, nil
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
		fmt.Fprintln(s.out, "提示: 放好 ffmpeg.exe 后可直接输入 retry 重试")
		s.lastFailedURLs = queue
		return 0, queue
	}

	if s.videoListFile != "" && !s.videoListReady {
		if err := createVideoListFile(s.videoListFile, s.fileExt); err != nil {
			fmt.Fprintf(s.out, "\n警告: 创建视频列表文件失败: %v\n", err)
		} else {
			fmt.Fprintf(s.out, "视频列表文件已创建: %s (格式: %s)\n", s.videoListFile, s.fileExt)
			s.videoListReady = true
		}
	}

	succeeded := 0
	var failedURLs []string
	var failedReasons []string
	needRelogin := false

	for i, urlStr := range queue {
		fmt.Fprintf(s.out, "\n[%d/%d] 处理 URL: %s\n", i+1, len(queue), urlStr)
		_, _, err := s.processURLFunc(urlStr, s.saveDir, s.thread, s.config, s.videoListFile, s.fileExt, i+1)
		if err != nil {
			fmt.Fprintf(s.out, "失败: %v\n", err)
			failedURLs = append(failedURLs, urlStr)
			failedReasons = append(failedReasons, err.Error())
			errText := err.Error()
			if strings.Contains(errText, "重新登录") || strings.Contains(errText, "-login") {
				needRelogin = true
			}
		} else {
			succeeded++
		}
	}

	s.lastFailedURLs = failedURLs

	fmt.Fprintln(s.out, "\n==================== 下载汇总 ====================")
	fmt.Fprintf(s.out, "成功: %d / %d  失败: %d\n", succeeded, len(queue), len(failedURLs))
	fmt.Fprintf(s.out, "保存目录: %s\n", displayAbsPath(s.saveDir))
	if len(failedURLs) > 0 {
		fmt.Fprintln(s.out, "失败链接:")
		for i, u := range failedURLs {
			fmt.Fprintf(s.out, "  %d. %s\n     原因: %s\n", i+1, u, failedReasons[i])
		}
		if needRelogin {
			fmt.Fprintln(s.out, "提示: 检测到登录可能已过期，请先输入 login 重新登录，再输入 retry 重试。")
		} else {
			fmt.Fprintln(s.out, "提示: 可直接输入 retry 重试失败的链接。")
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
	normalized := filepath.Clean(cleaned) + string(filepath.Separator)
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

func (s *InteractiveSession) Run() {
	fmt.Fprintln(s.out, "\n交互式下载模式（支持单条/多条链接批量下载、拖入 txt 文件）")
	s.printStatus()
	s.printHelp()

	scanner := bufio.NewScanner(s.in)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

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

		urls, sourceFile, err := resolveInputToken(trimmed)
		if err != nil {
			fmt.Fprintf(s.out, "提示: %v\n", err)
			continue
		}
		if sourceFile != "" {
			if len(urls) == 0 {
				fmt.Fprintf(s.out, "警告: 文件 %s 中未找到有效链接。\n", sourceFile)
				continue
			}
			pending = append(pending, urls...)
			fmt.Fprintf(s.out, "已从 %s 读取 %d 条链接（当前共 %d 条，按回车开始下载）\n", sourceFile, len(urls), len(pending))
		} else {
			pending = append(pending, urls...)
			fmt.Fprintf(s.out, "已添加 %d 条链接（当前共 %d 条，可继续粘贴或直接按回车开始下载）\n", len(urls), len(pending))
		}
	}

	if err := scanner.Err(); err != nil {
		fmt.Fprintf(s.out, "\n读取输入时出错: %v\n", err)
	}
	if len(pending) > 0 {
		s.downloadBatch(pending)
	}
}
