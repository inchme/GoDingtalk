package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"GoDingtalk/M3u8Downloader"
)

type fakeFileInfo struct {
	os.FileInfo
	isDir bool
}

func (f fakeFileInfo) IsDir() bool { return f.isDir }

func TestCleanDroppedPath(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{"double quotes with spaces", `  "/tmp/my folder/urls.txt"  `, "/tmp/my folder/urls.txt"},
		{"single quotes", `'/tmp/my urls.txt'`, "/tmp/my urls.txt"},
		{"powershell drag prefix", `& '/tmp/my urls.txt'`, "/tmp/my urls.txt"},
		{"utf8 bom prefix", "\ufeff\"/tmp/urls.txt\"", "/tmp/urls.txt"},
		{"plain path", "/tmp/urls.txt", "/tmp/urls.txt"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cleanDroppedPath(tt.raw); got != tt.want {
				t.Fatalf("cleanDroppedPath(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestSplitDroppedTokensAndMultiFileLine(t *testing.T) {
	tmpDir := t.TempDir()
	file1 := filepath.Join(tmpDir, "list one.txt")
	file2 := filepath.Join(tmpDir, "list two.txt")
	if err := os.WriteFile(file1, []byte("https://example.com/?roomId=1&liveUuid=a\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file2, []byte("https://example.com/?roomId=2&liveUuid=b\n"), 0644); err != nil {
		t.Fatal(err)
	}

	line := `"` + file1 + `" "` + file2 + `"`
	tokens := splitDroppedTokens(line)
	if len(tokens) != 2 {
		t.Fatalf("splitDroppedTokens(%q) = %#v, want 2 tokens", line, tokens)
	}

	urls, files, err := resolveInputLine(line)
	if err != nil {
		t.Fatalf("resolveInputLine() error = %v", err)
	}
	if len(files) != 2 || len(urls) != 2 {
		t.Fatalf("resolveInputLine() = (%v, %v), want 2 files and 2 urls", urls, files)
	}

	// Unquoted single existing file path containing spaces must remain intact.
	unquotedTokens := splitDroppedTokens(file1)
	if !reflect.DeepEqual(unquotedTokens, []string{file1}) {
		t.Fatalf("splitDroppedTokens(unquoted) = %#v, want [%q]", unquotedTokens, file1)
	}

	// Windows backslashes must not be treated as escapes.
	winLine := `& 'C:\Users\demo\my list.txt' 'C:\Users\demo\second.txt'`
	winTokens := splitDroppedTokens(winLine)
	wantWin := []string{`'C:\Users\demo\my list.txt'`, `'C:\Users\demo\second.txt'`}
	if !reflect.DeepEqual(winTokens, wantWin) {
		t.Fatalf("splitDroppedTokens(win) = %#v, want %#v", winTokens, wantWin)
	}
}

func TestDedupeURLs(t *testing.T) {
	in := []string{
		"https://example.com/?roomId=1&liveUuid=a",
		"https://example.com/?roomId=2&liveUuid=b",
		"https://example.com/?roomId=1&liveUuid=a",
		"https://example.com/?roomId=3&liveUuid=c",
		"https://example.com/?roomId=2&liveUuid=b",
	}
	got, dups := dedupeURLs(in)
	want := []string{
		"https://example.com/?roomId=1&liveUuid=a",
		"https://example.com/?roomId=2&liveUuid=b",
		"https://example.com/?roomId=3&liveUuid=c",
	}
	if dups != 2 || !reflect.DeepEqual(got, want) {
		t.Fatalf("dedupeURLs() = (%v, %d), want (%v, 2)", got, dups, want)
	}
}

func TestExtractURLsFromLine(t *testing.T) {
	tests := []struct {
		name string
		line string
		want []string
	}{
		{
			name: "plain url",
			line: "https://n.dingtalk.com/dingding/live-room/index.html?roomId=1&liveUuid=2",
			want: []string{"https://n.dingtalk.com/dingding/live-room/index.html?roomId=1&liveUuid=2"},
		},
		{
			name: "dingtalk share text with chinese punctuation",
			line: "【钉钉直播】回放链接：https://n.dingtalk.com/dingding/live-room/index.html?roomId=1&liveUuid=2，欢迎观看！",
			want: []string{"https://n.dingtalk.com/dingding/live-room/index.html?roomId=1&liveUuid=2"},
		},
		{
			name: "multiple urls with trailing punctuation",
			line: "(https://example.com/?roomId=1&liveUuid=a), https://example.com/?roomId=2&liveUuid=b;",
			want: []string{
				"https://example.com/?roomId=1&liveUuid=a",
				"https://example.com/?roomId=2&liveUuid=b",
			},
		},
		{
			name: "non url text",
			line: "just some text without links",
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractURLsFromLine(tt.line)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("extractURLsFromLine(%q) = %#v, want %#v", tt.line, got, tt.want)
			}
		})
	}
}

func TestReadURLsFromFile(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "urls.txt")
	content := "\ufeff# comment line\r\n" +
		"\r\n" +
		"  https://example.com/?roomId=1&liveUuid=a  \r\n" +
		"分享文本 https://example.com/?roomId=2&liveUuid=b，点开看\r\n" +
		"not-a-url\r\n"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	got, err := readURLsFromFile(path)
	if err != nil {
		t.Fatalf("readURLsFromFile() error = %v", err)
	}
	want := []string{
		"https://example.com/?roomId=1&liveUuid=a",
		"https://example.com/?roomId=2&liveUuid=b",
		"not-a-url",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("readURLsFromFile() = %#v, want %#v", got, want)
	}
}

func TestResolveInputTokenAndBatchArgs(t *testing.T) {
	tmpDir := t.TempDir()
	file1 := filepath.Join(tmpDir, "list1.txt")
	file2 := filepath.Join(tmpDir, "list2.txt")
	emptyFile := filepath.Join(tmpDir, "empty.txt")

	if err := os.WriteFile(file1, []byte("https://example.com/?roomId=1&liveUuid=a\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file2, []byte("# comment\nhttps://example.com/?roomId=2&liveUuid=b\nhttps://example.com/?roomId=1&liveUuid=a\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(emptyFile, []byte("# only comment\n\n"), 0644); err != nil {
		t.Fatal(err)
	}

	urls, src, err := resolveInputToken(`"` + file1 + `"`)
	if err != nil {
		t.Fatalf("resolveInputToken(file1) error = %v", err)
	}
	if src != file1 || len(urls) != 1 {
		t.Fatalf("resolveInputToken(file1) = (%v, %q), want 1 url from %q", urls, src, file1)
	}

	batch, err := resolveBatchArgs([]string{file1, file2, "https://example.com/?roomId=3&liveUuid=c"})
	if err != nil {
		t.Fatalf("resolveBatchArgs() error = %v", err)
	}
	want := []string{
		"https://example.com/?roomId=1&liveUuid=a",
		"https://example.com/?roomId=2&liveUuid=b",
		"https://example.com/?roomId=3&liveUuid=c",
	}
	if !reflect.DeepEqual(batch, want) {
		t.Fatalf("resolveBatchArgs() = %#v, want %#v", batch, want)
	}

	if _, err := resolveBatchArgs([]string{emptyFile}); err == nil {
		t.Fatal("resolveBatchArgs(emptyFile) error = nil, want non-nil")
	}
	if _, _, err := resolveInputToken("not-a-file-or-url"); err == nil {
		t.Fatal("resolveInputToken(invalid) error = nil, want non-nil")
	}
}

func newTestSession(input string, tmpDir string) (*InteractiveSession, *bytes.Buffer, string) {
	cfgPath := filepath.Join(tmpDir, "config.json")
	cfg := &Config{
		ThreadCount:   10,
		SaveDirectory: filepath.Join(tmpDir, "video") + string(filepath.Separator),
		CookiesFile:   filepath.Join(tmpDir, "cookies.json"),
		ChromeTimeout: 20,
		HTTPTimeout:   30,
	}
	var out bytes.Buffer
	s := newInteractiveSession(strings.NewReader(input), &out, cfg, cfgPath, cfg.SaveDirectory, cfg.ThreadCount, "", "", false)
	s.checkCookies = func(string) bool { return true }
	s.loginFunc = func(*Config) error { return nil }
	s.findFFmpegFunc = func() (string, error) { return "/usr/bin/ffmpeg", nil }
	s.openDirFunc = func(string) error { return nil }
	return s, &out, cfgPath
}

func TestInteractiveSessionRun(t *testing.T) {
	t.Run("single url then 0 exit", func(t *testing.T) {
		tmpDir := t.TempDir()
		s, out, _ := newTestSession("1\nhttps://example.com/?roomId=1&liveUuid=a\n\n0\n", tmpDir)
		var processed []string
		s.processURLFunc = func(urlStr, _ string, _ int, _ *Config, _, _ string, _ int) (string, time.Time, error) {
			processed = append(processed, urlStr)
			return "ok", time.Time{}, nil
		}

		s.Run()

		if !reflect.DeepEqual(processed, []string{"https://example.com/?roomId=1&liveUuid=a"}) {
			t.Fatalf("processed = %v", processed)
		}
		if !strings.Contains(out.String(), "已添加 1 条链接") || !strings.Contains(out.String(), "成功: 1 / 1  失败: 0") {
			t.Fatalf("unexpected output: %s", out.String())
		}
	})

	t.Run("multi-line batch urls", func(t *testing.T) {
		tmpDir := t.TempDir()
		input := "1\nhttps://example.com/?roomId=1&liveUuid=a\nhttps://example.com/?roomId=2&liveUuid=b\n\n0\n"
		s, out, _ := newTestSession(input, tmpDir)
		var processed []string
		s.processURLFunc = func(urlStr, _ string, _ int, _ *Config, _, _ string, _ int) (string, time.Time, error) {
			processed = append(processed, urlStr)
			return "ok", time.Time{}, nil
		}

		s.Run()

		if len(processed) != 2 {
			t.Fatalf("processed count = %d, want 2 (%v)", len(processed), processed)
		}
		if !strings.Contains(out.String(), "成功: 2 / 2  失败: 0") {
			t.Fatalf("unexpected output: %s", out.String())
		}
	})

	t.Run("dropped quoted txt file", func(t *testing.T) {
		tmpDir := t.TempDir()
		txtPath := filepath.Join(tmpDir, "my urls.txt")
		if err := os.WriteFile(txtPath, []byte("https://example.com/?roomId=1&liveUuid=a\nhttps://example.com/?roomId=2&liveUuid=b\n"), 0644); err != nil {
			t.Fatal(err)
		}
		s, out, _ := newTestSession("1\n\""+txtPath+"\"\n\n0\n", tmpDir)
		var processed []string
		s.processURLFunc = func(urlStr, _ string, _ int, _ *Config, _, _ string, _ int) (string, time.Time, error) {
			processed = append(processed, urlStr)
			return "ok", time.Time{}, nil
		}

		s.Run()

		if len(processed) != 2 {
			t.Fatalf("processed count = %d, want 2", len(processed))
		}
		if !strings.Contains(out.String(), "已拖入: "+txtPath) || !strings.Contains(out.String(), "共 2 条链接") {
			t.Fatalf("expected dropped file confirmation, got: %s", out.String())
		}
	})

	t.Run("partial failure then post-failure 1 retry only failed urls", func(t *testing.T) {
		tmpDir := t.TempDir()
		u1 := "https://example.com/?roomId=1&liveUuid=a"
		u2 := "https://example.com/?roomId=2&liveUuid=b"
		// Answer "n" to mid-batch prompt, "1" at post-failure prompt to retry only u2.
		input := "1\n" + u1 + "\n" + u2 + "\n\nn\n1\n0\n"
		s, out, _ := newTestSession(input, tmpDir)

		attempts := map[string]int{}
		var retried []string
		s.processURLFunc = func(urlStr, _ string, _ int, _ *Config, _, _ string, _ int) (string, time.Time, error) {
			attempts[urlStr]++
			if urlStr == u2 && attempts[urlStr] == 1 {
				return "", time.Time{}, errors.New("登录可能已过期，请使用 -login 参数重新登录")
			}
			if attempts[urlStr] == 2 {
				retried = append(retried, urlStr)
			}
			return "ok", time.Time{}, nil
		}

		s.Run()

		if !reflect.DeepEqual(retried, []string{u2}) {
			t.Fatalf("retried = %v, want [%s]", retried, u2)
		}
		if !strings.Contains(out.String(), "输入 1 立即重试") || !strings.Contains(out.String(), "输入 2 导出到 failed_urls.txt") {
			t.Fatalf("expected post-failure numbered prompt, got: %s", out.String())
		}
	})

	t.Run("mid-batch auth failure auto-relogin continues seamlessly", func(t *testing.T) {
		tmpDir := t.TempDir()
		u1 := "https://example.com/?roomId=1&liveUuid=a"
		u2 := "https://example.com/?roomId=2&liveUuid=b"
		// Blank line accepts default Y for mid-batch re-login prompt.
		input := "1\n" + u1 + "\n" + u2 + "\n\n\n0\n"
		s, out, _ := newTestSession(input, tmpDir)

		loggedIn := false
		loginCalls := 0
		s.loginFunc = func(*Config) error {
			loginCalls++
			loggedIn = true
			return nil
		}
		var succeeded []string
		s.processURLFunc = func(urlStr, _ string, _ int, _ *Config, _, _ string, _ int) (string, time.Time, error) {
			if !loggedIn {
				return "", time.Time{}, errors.New("登录可能已过期，请使用 -login 参数重新登录")
			}
			succeeded = append(succeeded, urlStr)
			return "ok", time.Time{}, nil
		}

		s.Run()

		if loginCalls != 1 {
			t.Fatalf("loginCalls = %d, want 1", loginCalls)
		}
		if !reflect.DeepEqual(succeeded, []string{u1, u2}) {
			t.Fatalf("succeeded = %v, want [%s %s]", succeeded, u1, u2)
		}
		if !strings.Contains(out.String(), "成功: 2 / 2  失败: 0") {
			t.Fatalf("unexpected output: %s", out.String())
		}
	})

	t.Run("skip existing mp4 video", func(t *testing.T) {
		tmpDir := t.TempDir()
		s, out, _ := newTestSession("1\nhttps://example.com/?roomId=1&liveUuid=a\n\n0\n", tmpDir)
		s.processURLFunc = func(string, string, int, *Config, string, string, int) (string, time.Time, error) {
			return "existing", time.Time{}, errVideoAlreadyExists
		}

		s.Run()

		if !strings.Contains(out.String(), "成功: 0 / 1  跳过: 1  失败: 0") {
			t.Fatalf("unexpected output: %s", out.String())
		}
	})

	t.Run("menu 2 login, 3 open, 4 rejects file and persists dir, dedupe, continuous count", func(t *testing.T) {
		tmpDir := t.TempDir()
		existingFile := filepath.Join(tmpDir, "not-a-dir.txt")
		if err := os.WriteFile(existingFile, []byte("hi"), 0644); err != nil {
			t.Fatal(err)
		}
		newDir := filepath.Join(tmpDir, "out videos")
		u1 := "https://example.com/?roomId=1&liveUuid=a"
		u2 := "https://example.com/?roomId=2&liveUuid=b"
		input := strings.Join([]string{
			"2",
			"3",
			"4",
			`"` + existingFile + `"`,
			"4",
			`"` + newDir + `"`,
			"1",
			u1,
			u1, // duplicate should be dropped
			"",
			"1",
			u2,
			"",
			"0",
		}, "\n") + "\n"
		s, out, cfgPath := newTestSession(input, tmpDir)
		loginCalls := 0
		s.loginFunc = func(*Config) error {
			loginCalls++
			return nil
		}
		opened := ""
		s.openDirFunc = func(dir string) error {
			opened = dir
			return nil
		}
		var counts []int
		var seen []string
		var gotDir string
		s.processURLFunc = func(urlStr, saveDir string, _ int, _ *Config, _, _ string, count int) (string, time.Time, error) {
			seen = append(seen, urlStr)
			counts = append(counts, count)
			gotDir = saveDir
			return "ok", time.Time{}, nil
		}

		s.Run()

		if loginCalls != 1 {
			t.Fatalf("loginCalls = %d, want 1", loginCalls)
		}
		if opened == "" {
			t.Fatal("expected menu 3 to call openDirFunc")
		}
		wantDir := filepath.Clean(newDir) + string(filepath.Separator)
		if gotDir != wantDir {
			t.Fatalf("gotDir = %q, want %q", gotDir, wantDir)
		}
		if !strings.Contains(out.String(), "是一个文件") {
			t.Fatalf("expected file rejection message, got: %s", out.String())
		}
		if !strings.Contains(out.String(), "已自动去重 1 条") {
			t.Fatalf("expected dedupe message, got: %s", out.String())
		}
		if !reflect.DeepEqual(seen, []string{u1, u2}) {
			t.Fatalf("seen = %v, want [%s %s]", seen, u1, u2)
		}
		if !reflect.DeepEqual(counts, []int{1, 2}) {
			t.Fatalf("processedCounts = %v, want [1 2]", counts)
		}

		rawCfg, err := os.ReadFile(cfgPath)
		if err != nil {
			t.Fatalf("ReadFile(config.json) error = %v", err)
		}
		var saved Config
		if err := json.Unmarshal(rawCfg, &saved); err != nil {
			t.Fatalf("Unmarshal(config.json) error = %v", err)
		}
		if saved.SaveDirectory != wantDir {
			t.Fatalf("saved config dir = %q, want %q", saved.SaveDirectory, wantDir)
		}
	})

	t.Run("missing cookies auto-triggers login before download", func(t *testing.T) {
		tmpDir := t.TempDir()
		s, _, _ := newTestSession("1\nhttps://example.com/?roomId=1&liveUuid=a\n\n0\n", tmpDir)
		s.checkCookies = func(string) bool { return false }
		loginCalls := 0
		s.loginFunc = func(*Config) error {
			loginCalls++
			return nil
		}
		processCalls := 0
		s.processURLFunc = func(string, string, int, *Config, string, string, int) (string, time.Time, error) {
			processCalls++
			return "ok", time.Time{}, nil
		}

		s.Run()

		if loginCalls != 1 || processCalls != 1 {
			t.Fatalf("loginCalls=%d processCalls=%d, want 1 and 1", loginCalls, processCalls)
		}
	})

	t.Run("missing ffmpeg keeps failed urls for retry", func(t *testing.T) {
		tmpDir := t.TempDir()
		u := "https://example.com/?roomId=1&liveUuid=a"
		s, out, _ := newTestSession("1\nhttps://example.com/?roomId=1&liveUuid=a\n\n0\n", tmpDir)

		ffmpegReady := false
		s.findFFmpegFunc = func() (string, error) {
			if !ffmpegReady {
				return "", errors.New("未找到 ffmpeg")
			}
			return "/usr/bin/ffmpeg", nil
		}
		processCalls := 0
		s.processURLFunc = func(urlStr, _ string, _ int, _ *Config, _, _ string, _ int) (string, time.Time, error) {
			processCalls++
			return "ok", time.Time{}, nil
		}

		// Direct non-interactive downloadBatch keeps failed URLs and prints icon-drop hint.
		succeeded, failed := s.downloadBatch([]string{u})
		if succeeded != 0 || !reflect.DeepEqual(failed, []string{u}) {
			t.Fatalf("downloadBatch() = (%d, %v), want (0, [%s])", succeeded, failed, u)
		}
		if processCalls != 0 {
			t.Fatalf("processCalls = %d, want 0 when ffmpeg missing", processCalls)
		}
		if !strings.Contains(out.String(), "未找到 ffmpeg") || !strings.Contains(out.String(), "先双击程序") {
			t.Fatalf("expected missing ffmpeg non-interactive hint, got: %s", out.String())
		}

		ffmpegReady = true
		s.Run()

		if processCalls != 1 {
			t.Fatalf("processCalls = %d, want 1 after retry", processCalls)
		}
	})

	t.Run("download mode 0 cancels and returns to menu, EOF flushes pending", func(t *testing.T) {
		tmpDir := t.TempDir()
		input := strings.Join([]string{
			"1",
			"https://example.com/?roomId=drop&liveUuid=1",
			"0",
			"1",
			"https://example.com/?roomId=eof&liveUuid=2",
		}, "\n")
		s, out, _ := newTestSession(input, tmpDir)

		var gotURLs []string
		s.processURLFunc = func(urlStr, _ string, _ int, _ *Config, _, _ string, _ int) (string, time.Time, error) {
			gotURLs = append(gotURLs, urlStr)
			return "ok", time.Time{}, nil
		}

		s.Run()

		if !reflect.DeepEqual(gotURLs, []string{"https://example.com/?roomId=eof&liveUuid=2"}) {
			t.Fatalf("gotURLs = %v, want only EOF url", gotURLs)
		}
		if !strings.Contains(out.String(), "已取消本次下载，返回主菜单") {
			t.Fatalf("expected cancel message, got: %s", out.String())
		}
	})
}

func TestGetLiveRoomPublicInfoSkipsExistingMP4(t *testing.T) {
	originalHTTPClient := httpClient
	originalNewDownloader := newDownloader
	originalFFmpeg := ffmpegFunc
	originalOverwrite := overwriteExisting
	t.Cleanup(func() {
		httpClient = originalHTTPClient
		newDownloader = originalNewDownloader
		ffmpegFunc = originalFFmpeg
		overwriteExisting = originalOverwrite
	})

	tmpDir := t.TempDir()
	cookiesFile := writeCookiesFile(t, tmpDir)
	config := &Config{CookiesFile: cookiesFile}
	httpClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return jsonHTTPResponse(`{"openLiveDetailModel":{"title":"demo:title","playbackUrl":"https://example.com/media.m3u8"}}`), nil
	})}

	existingMP4 := filepath.Join(tmpDir, "demo_title.mp4")
	if err := os.WriteFile(existingMP4, []byte("already-downloaded"), 0644); err != nil {
		t.Fatal(err)
	}

	downloadCalled := false
	newDownloader = func() M3u8Downloader.M3u8Downloader {
		downloadCalled = true
		return &fakeDownloader{defaultDownload: true}
	}
	ffmpegCalled := false
	ffmpegFunc = func(ts, tempDir, saveDir string) error {
		ffmpegCalled = true
		return nil
	}

	overwriteExisting = false
	_, _, err := getLiveRoomPublicInfo("room", "uuid", tmpDir, 2, config)
	if !errors.Is(err, errVideoAlreadyExists) {
		t.Fatalf("err = %v, want errVideoAlreadyExists", err)
	}
	if downloadCalled || ffmpegCalled {
		t.Fatalf("expected skip without download/ffmpeg, got download=%v ffmpeg=%v", downloadCalled, ffmpegCalled)
	}

	overwriteExisting = true
	_, _, err = getLiveRoomPublicInfo("room", "uuid", tmpDir, 2, config)
	if err != nil {
		t.Fatalf("overwrite getLiveRoomPublicInfo() error = %v", err)
	}
	if !downloadCalled || !ffmpegCalled {
		t.Fatalf("expected overwrite to invoke download/ffmpeg, got download=%v ffmpeg=%v", downloadCalled, ffmpegCalled)
	}
}

func TestActiveTempDirCleanup(t *testing.T) {
	dir, err := generateUniqueTempDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	registerActiveTempDir(dir)
	cleanupAllActiveTempDirs()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("expected temp dir %q to be removed by cleanupAllActiveTempDirs", dir)
	}
}

func TestFindFallbackBrowserPath(t *testing.T) {
	noLook := func(string) (string, error) { return "", errors.New("not found") }
	noEnv := func(string) string { return "" }
	chromeStd := `C:\Program Files\Google\Chrome\Application\chrome.exe`
	edgeStd := `C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`

	t.Run("non-windows returns empty", func(t *testing.T) {
		stat := func(string) (os.FileInfo, error) { return fakeFileInfo{}, nil }
		if got := findFallbackBrowserPath("linux", noLook, stat, noEnv); got != "" {
			t.Fatalf("got %q, want empty", got)
		}
	})

	t.Run("windows with chrome returns empty", func(t *testing.T) {
		stat := func(p string) (os.FileInfo, error) {
			if p == chromeStd {
				return fakeFileInfo{}, nil
			}
			return nil, os.ErrNotExist
		}
		if got := findFallbackBrowserPath("windows", noLook, stat, noEnv); got != "" {
			t.Fatalf("got %q, want empty when Chrome exists", got)
		}
	})

	t.Run("windows without chrome falls back to edge", func(t *testing.T) {
		stat := func(p string) (os.FileInfo, error) {
			if p == edgeStd {
				return fakeFileInfo{}, nil
			}
			return nil, os.ErrNotExist
		}
		if got := findFallbackBrowserPath("windows", noLook, stat, noEnv); got != edgeStd {
			t.Fatalf("got %q, want %q", got, edgeStd)
		}
	})
}

func TestGenerateUniqueTempDirCreatesMissingSaveDir(t *testing.T) {
	targetDir := filepath.Join(t.TempDir(), "nested", "videos")
	tempDir, err := generateUniqueTempDir(targetDir)
	if err != nil {
		t.Fatalf("generateUniqueTempDir() error = %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(tempDir) })

	if info, err := os.Stat(targetDir); err != nil || !info.IsDir() {
		t.Fatalf("expected saveDir %q to be created", targetDir)
	}
	if info, err := os.Stat(tempDir); err != nil || !info.IsDir() {
		t.Fatalf("expected tempDir %q to be created", tempDir)
	}
}

func TestResolveInteractiveSaveDir(t *testing.T) {
	exeDir := filepath.Join(t.TempDir(), "app")
	exeFn := func() (string, error) {
		return filepath.Join(exeDir, "GoDingtalk.exe"), nil
	}

	gotOwn := resolveInteractiveSaveDir("video/", true, exeFn)
	wantOwn := filepath.Clean(filepath.Join(exeDir, "video")) + string(filepath.Separator)
	if gotOwn != wantOwn {
		t.Fatalf("ownConsole relative = %q, want %q", gotOwn, wantOwn)
	}

	absDir := filepath.Join(t.TempDir(), "abs-videos")
	gotAbs := resolveInteractiveSaveDir(absDir, true, exeFn)
	wantAbs := filepath.Clean(absDir) + string(filepath.Separator)
	if gotAbs != wantAbs {
		t.Fatalf("ownConsole absolute = %q, want %q", gotAbs, wantAbs)
	}

	gotShell := resolveInteractiveSaveDir("video/", false, exeFn)
	wantShell := "video" + string(filepath.Separator)
	if gotShell != wantShell {
		t.Fatalf("shell relative = %q, want %q", gotShell, wantShell)
	}
}

func TestSanitizeFileNameWindowsEdgeCases(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"trailing dots and spaces", "第1期培训...  ", "第1期培训"},
		{"control chars", "a\tb\nc\x7fd", "a_b_c_d"},
		{"reserved CON", "CON", "_CON"},
		{"reserved lower nul", "nul", "_nul"},
		{"reserved COM1 with ext", "COM1.mp4", "_COM1.mp4"},
		{"only dots", "...", "unnamed_video"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sanitizeFileName(tt.input); got != tt.want {
				t.Fatalf("sanitizeFileName(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestMoveFileAtomically(t *testing.T) {
	tmpDir := t.TempDir()
	src := filepath.Join(tmpDir, "temp.mp4")
	dst := filepath.Join(tmpDir, "final.mp4")
	if err := os.WriteFile(src, []byte("mp4-data"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := moveFileAtomically(src, dst); err != nil {
		t.Fatalf("moveFileAtomically() error = %v", err)
	}
	data, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "mp4-data" {
		t.Fatalf("dst content = %q, want %q", string(data), "mp4-data")
	}
	if _, err := os.Stat(dst + ".part"); !os.IsNotExist(err) {
		t.Fatalf("leftover .part file should not exist")
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("source file should have been moved")
	}
}

func buildTestFFmpegZip(t *testing.T, entryName string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(entryName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestExtractAndDownloadPortableFFmpeg(t *testing.T) {
	wantContent := []byte("fake-ffmpeg-binary")
	zipBytes := buildTestFFmpegZip(t, "ffmpeg-7.0-essentials/bin/ffmpeg.exe", wantContent)

	t.Run("extractFFmpegFromZip", func(t *testing.T) {
		dest := filepath.Join(t.TempDir(), "ffmpeg.exe")
		if err := extractFFmpegFromZip(bytes.NewReader(zipBytes), int64(len(zipBytes)), dest); err != nil {
			t.Fatalf("extractFFmpegFromZip() error = %v", err)
		}
		got, err := os.ReadFile(dest)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, wantContent) {
			t.Fatalf("extracted content = %q, want %q", got, wantContent)
		}
		if _, err := os.Stat(dest + ".part"); !os.IsNotExist(err) {
			t.Fatalf("leftover .part file should not exist")
		}
	})

	t.Run("downloadPortableFFmpeg", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/zip")
			_, _ = w.Write(zipBytes)
		}))
		defer srv.Close()

		dest := filepath.Join(t.TempDir(), "bin", "ffmpeg.exe")
		var out bytes.Buffer
		if err := downloadPortableFFmpeg(&out, srv.URL+"/ffmpeg.zip", dest, srv.Client()); err != nil {
			t.Fatalf("downloadPortableFFmpeg() error = %v", err)
		}
		got, err := os.ReadFile(dest)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, wantContent) {
			t.Fatalf("downloaded content = %q, want %q", got, wantContent)
		}
	})
}

func TestInteractiveSessionNewCommands(t *testing.T) {
	t.Run("startup login check then menu 2 refreshes status", func(t *testing.T) {
		tmpDir := t.TempDir()
		s, out, _ := newTestSession("2\n0\n", tmpDir)
		loggedIn := false
		s.checkCookies = func(string) bool { return loggedIn }
		s.loginFunc = func(*Config) error {
			loggedIn = true
			return nil
		}

		s.Run()

		output := out.String()
		beforeIdx := strings.Index(output, "登录状态: 未登录（请先输入 2 登录）")
		loginIdx := strings.Index(output, "登录成功，Cookies 已更新！")
		afterIdx := strings.Index(output, "登录状态: 已登录")
		if beforeIdx < 0 || loginIdx < 0 || afterIdx < 0 || !(beforeIdx < loginIdx && loginIdx < afterIdx) {
			t.Fatalf("expected startup unlogged -> login -> refreshed logged status, got:\n%s", output)
		}
		if !strings.Contains(output, "  1. 下载") || !strings.Contains(output, "  2. 登录") || !strings.Contains(output, "  0. 退出") {
			t.Fatalf("expected simplified numbered menu, got:\n%s", output)
		}
	})

	t.Run("main menu rejects direct pasted url until 1 is entered", func(t *testing.T) {
		tmpDir := t.TempDir()
		s, out, _ := newTestSession("https://example.com/?roomId=1&liveUuid=a\n0\n", tmpDir)
		processCalls := 0
		s.processURLFunc = func(string, string, int, *Config, string, string, int) (string, time.Time, error) {
			processCalls++
			return "ok", time.Time{}, nil
		}

		s.Run()

		if processCalls != 0 {
			t.Fatalf("processCalls = %d, want 0 without entering download mode", processCalls)
		}
		if !strings.Contains(out.String(), "请先输入 1 进入下载模式") {
			t.Fatalf("expected guidance to press 1 first, got:\n%s", out.String())
		}
	})

	t.Run("download mode blank enter stays, 0 cancels and returns to menu without exiting", func(t *testing.T) {
		tmpDir := t.TempDir()
		s, out, _ := newTestSession("1\n\nhttps://example.com/?roomId=drop&liveUuid=1\n0\n0\n", tmpDir)
		processCalls := 0
		s.processURLFunc = func(string, string, int, *Config, string, string, int) (string, time.Time, error) {
			processCalls++
			return "ok", time.Time{}, nil
		}

		s.Run()

		if processCalls != 0 {
			t.Fatalf("processCalls = %d, want 0 after canceling", processCalls)
		}
		output := out.String()
		if !strings.Contains(output, "尚未添加链接") || !strings.Contains(output, "已取消本次下载，返回主菜单") || !strings.Contains(output, "再见！") {
			t.Fatalf("unexpected output:\n%s", output)
		}
	})

	t.Run("download mode rejects dropped folder with hint to menu 4", func(t *testing.T) {
		tmpDir := t.TempDir()
		folder := filepath.Join(tmpDir, "my_dir")
		if err := os.Mkdir(folder, 0755); err != nil {
			t.Fatal(err)
		}
		s, out, _ := newTestSession("1\n\""+folder+"\"\n0\n0\n", tmpDir)

		s.Run()

		if !strings.Contains(out.String(), "这是一个文件夹") || !strings.Contains(out.String(), "选择 4") {
			t.Fatalf("expected folder drop hint, got:\n%s", out.String())
		}
	})

	t.Run("download mode shows dropped txt files and waits for enter", func(t *testing.T) {
		tmpDir := t.TempDir()
		file1 := filepath.Join(tmpDir, "a.txt")
		file2 := filepath.Join(tmpDir, "b.txt")
		u1 := "https://example.com/?roomId=1&liveUuid=a"
		u2 := "https://example.com/?roomId=2&liveUuid=b"
		if err := os.WriteFile(file1, []byte(u1+"\n"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file2, []byte(u2+"\n"), 0644); err != nil {
			t.Fatal(err)
		}

		// Without blank Enter, 0 cancels without downloading.
		sCancel, outCancel, _ := newTestSession("1\n\""+file1+"\"\n0\n0\n", tmpDir)
		cancelCalls := 0
		sCancel.processURLFunc = func(string, string, int, *Config, string, string, int) (string, time.Time, error) {
			cancelCalls++
			return "ok", time.Time{}, nil
		}
		sCancel.Run()
		if cancelCalls != 0 {
			t.Fatalf("expected 0 downloads without Enter, got %d", cancelCalls)
		}
		if !strings.Contains(outCancel.String(), "已拖入: "+file1) {
			t.Fatalf("expected single file drop message, got:\n%s", outCancel.String())
		}

		// Multiple files dropped on one line download only after Enter.
		sMulti, outMulti, _ := newTestSession("1\n\""+file1+"\" \""+file2+"\"\n\n0\n", tmpDir)
		var processed []string
		sMulti.processURLFunc = func(urlStr, _ string, _ int, _ *Config, _, _ string, _ int) (string, time.Time, error) {
			processed = append(processed, urlStr)
			return "ok", time.Time{}, nil
		}
		sMulti.Run()
		if !reflect.DeepEqual(processed, []string{u1, u2}) {
			t.Fatalf("processed = %v, want [%s %s]", processed, u1, u2)
		}
		if !strings.Contains(outMulti.String(), "已拖入 2 个文件") {
			t.Fatalf("expected multi-file drop message, got:\n%s", outMulti.String())
		}
	})

	t.Run("post-failure option 2 exports failed_urls.txt", func(t *testing.T) {
		tmpDir := t.TempDir()
		t.Chdir(tmpDir)
		failURL := "https://example.com/?roomId=9&liveUuid=bad"
		s, out, _ := newTestSession("1\n"+failURL+"\n\n2\n0\n", tmpDir)
		s.processURLFunc = func(string, string, int, *Config, string, string, int) (string, time.Time, error) {
			return "", time.Time{}, errors.New("network timeout")
		}

		s.Run()

		outPath := filepath.Join(tmpDir, "failed_urls.txt")
		data, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("ReadFile(%s) error = %v", outPath, err)
		}
		if got := strings.TrimSpace(string(data)); got != failURL {
			t.Fatalf("exported = %q, want %q", got, failURL)
		}
		if !strings.Contains(out.String(), "已导出 1 条失败链接") {
			t.Fatalf("unexpected output: %s", out.String())
		}
	})

	t.Run("missing ffmpeg auto-install prompt proceeds immediately", func(t *testing.T) {
		tmpDir := t.TempDir()
		u := "https://example.com/?roomId=1&liveUuid=a"
		s, out, _ := newTestSession("1\n"+u+"\n\nY\n0\n", tmpDir)
		ready := false
		installCalls := 0
		s.findFFmpegFunc = func() (string, error) {
			if !ready {
				return "", errors.New("未找到 ffmpeg")
			}
			return "/usr/bin/ffmpeg", nil
		}
		s.installFFmpegFunc = func(w io.Writer) error {
			installCalls++
			ready = true
			return nil
		}
		processCalls := 0
		s.processURLFunc = func(string, string, int, *Config, string, string, int) (string, time.Time, error) {
			processCalls++
			return "ok", time.Time{}, nil
		}

		s.Run()

		if installCalls != 1 || processCalls != 1 {
			t.Fatalf("installCalls=%d processCalls=%d, want 1 and 1", installCalls, processCalls)
		}
		if !strings.Contains(out.String(), "FFmpeg 已就绪，继续开始下载") {
			t.Fatalf("unexpected output: %s", out.String())
		}
	})

	t.Run("missing ffmpeg prompt declined returns cleanly", func(t *testing.T) {
		tmpDir := t.TempDir()
		u := "https://example.com/?roomId=1&liveUuid=a"
		s, out, _ := newTestSession("1\n"+u+"\n\nn\n\n0\n", tmpDir)
		s.findFFmpegFunc = func() (string, error) {
			return "", errors.New("未找到 ffmpeg")
		}
		installCalls := 0
		s.installFFmpegFunc = func(w io.Writer) error {
			installCalls++
			return nil
		}

		s.Run()

		if installCalls != 0 {
			t.Fatalf("installCalls = %d, want 0 when declined", installCalls)
		}
		if !strings.Contains(out.String(), "放好 ffmpeg.exe 后可选择 1 重试") {
			t.Fatalf("unexpected output: %s", out.String())
		}
	})
}

type failingDownloaderWithErr struct {
	fakeDownloader
	err error
}

func (f *failingDownloaderWithErr) LastError() error { return f.err }

func TestM3u8DownPropagatesLastError(t *testing.T) {
	origNew := newDownloader
	origFFmpeg := ffmpegFunc
	t.Cleanup(func() {
		newDownloader = origNew
		ffmpegFunc = origFFmpeg
	})
	newDownloader = func() M3u8Downloader.M3u8Downloader {
		return &failingDownloaderWithErr{err: errors.New("HTTP 403 forbidden")}
	}
	ffmpegFunc = func(ts, tempDir, saveDir string) error { return nil }

	err := M3u8Down("video", "https://example.com/a.m3u8", t.TempDir(), 1, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "HTTP 403 forbidden") {
		t.Fatalf("M3u8Down() err = %v, want it to contain HTTP 403 forbidden", err)
	}
}
