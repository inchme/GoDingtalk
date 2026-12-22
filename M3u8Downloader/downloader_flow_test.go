package M3u8Downloader

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type testRoundTripFunc func(*http.Request) (*http.Response, error)

func (f testRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestGetAllNonDirectoryFile(t *testing.T) {
	tmpDir := t.TempDir()
	fileA := filepath.Join(tmpDir, "a.txt")
	fileB := filepath.Join(tmpDir, "b.txt")
	if err := os.WriteFile(fileA, []byte("a"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fileB, []byte("b"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(tmpDir, "sub"), 0755); err != nil {
		t.Fatal(err)
	}

	files, err := getAllNonDirectoryFile(tmpDir)
	if err != nil {
		t.Fatalf("getAllNonDirectoryFile() error = %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("len(files) = %d, want 2", len(files))
	}
}

func TestHTTPHelpers(t *testing.T) {
	originalClient := httpClient
	t.Cleanup(func() { httpClient = originalClient })

	httpClient = &http.Client{Transport: testRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader("body")),
			Header:     make(http.Header),
		}, nil
	})}

	body, exception, _ := httpGet("https://example.com")
	if exception != NoException {
		t.Fatalf("httpGet() exception = %v", exception)
	}
	data, err := io.ReadAll(body)
	_ = body.Close()
	if err != nil || string(data) != "body" {
		t.Fatalf("httpGet() body = %q, err = %v", data, err)
	}

	httpClient = &http.Client{Transport: testRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusBadGateway,
			Body:       io.NopCloser(strings.NewReader("bad")),
			Header:     make(http.Header),
		}, nil
	})}
	_, exception, _ = httpGet("https://example.com")
	if exception != HttpException {
		t.Fatalf("httpGet() exception = %v, want %v", exception, HttpException)
	}

	httpClient = &http.Client{Transport: testRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		return nil, errors.New("lookup example.invalid: no such host")
	})}
	_, exception, _ = httpGet("https://example.invalid")
	if exception != NetworkException {
		t.Fatalf("httpGet() exception = %v, want %v", exception, NetworkException)
	}
}

func TestDownloaderHTTPAndMergeFlow(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/playlist.m3u8":
			_, _ = fmt.Fprint(w, "#EXTM3U\nsegment1.ts\nsegment2.ts\n")
		case "/segment1.ts":
			_, _ = w.Write([]byte("A"))
		case "/segment2.ts":
			_, _ = w.Write([]byte("B"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	tmpDir := t.TempDir()
	md := NewDownloader().(*m3u8downloader)
	md.SetUrl(server.URL + "/playlist.m3u8")
	md.SetMovieName("movie")
	md.SetSaveDirectory(tmpDir)
	md.SetNumOfThread(2)

	if err := md.Download(); err != nil {
		t.Fatalf("Download() error = %v", err)
	}
	if len(md.suffixList) != 2 {
		t.Fatalf("len(suffixList) = %d, want 2", len(md.suffixList))
	}
	if err := md.MergeFile(); err != nil {
		t.Fatalf("MergeFile() error = %v", err)
	}

	data, err := os.ReadFile(filepath.Join(tmpDir, "movie.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); got != "AB" {
		t.Fatalf("merged file = %q, want %q", got, "AB")
	}
}

func TestDefaultDownloadAndShowBar(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/playlist.m3u8":
			_, _ = fmt.Fprint(w, "#EXTM3U\nsegment1.ts\n")
		case "/segment1.ts":
			_, _ = w.Write([]byte("A"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	tmpDir := t.TempDir()
	md := NewDownloader().(*m3u8downloader)
	md.SetUrl(server.URL + "/playlist.m3u8")
	md.SetMovieName("movie")
	md.SetSaveDirectory(tmpDir)
	md.SetNumOfThread(1)
	md.SetIfShowTheBar(true)

	if !md.DefaultDownload() {
		t.Fatal("DefaultDownload() = false, want true")
	}

	if _, err := os.Stat(filepath.Join(tmpDir, "movie.ts")); err != nil {
		t.Fatalf("merged output missing: %v", err)
	}
}

func TestParseM3u8FileEncryptedAndMergeFileInDir(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/master.m3u8":
			_, _ = fmt.Fprint(w, "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=123\nmedia.m3u8\n")
		case "/media.m3u8":
			_, _ = fmt.Fprint(w, "#EXTM3U\nsegment.ts\n")
		case "/segment.ts":
			_, _ = w.Write([]byte("segment"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	md := NewDownloader().(*m3u8downloader)
	result, err := md.ParseM3u8FileEncrypted(server.URL + "/master.m3u8")
	if err != nil {
		t.Fatalf("ParseM3u8FileEncrypted() error = %v", err)
	}
	if len(result.M3u8.Segments) != 1 || result.M3u8.Segments[0].URI != "segment.ts" {
		t.Fatalf("ParseM3u8FileEncrypted() result = %+v", result.M3u8.Segments)
	}

	tmpDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmpDir, "0000.ts"), []byte("one"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "0001.ts"), []byte("two"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := md.MergeFileInDir(tmpDir+string(os.PathSeparator), "merged.ts"); err != nil {
		t.Fatalf("MergeFileInDir() error = %v", err)
	}

	data, err := os.ReadFile(filepath.Join(tmpDir, "merged.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); got != "onetwo" {
		t.Fatalf("MergeFileInDir() output = %q", got)
	}
}

func TestMiscDownloaderHelpers(t *testing.T) {
	cfg := &DownloadConfig{VideoName: "movie.ts", SaveDirectory: "out/"}
	md := NewDownloaderWithConfig(cfg).(*m3u8downloader)
	if md.config != cfg {
		t.Fatal("NewDownloaderWithConfig() did not use provided config")
	}

	bodyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("payload"))
	}))
	defer bodyServer.Close()

	body := md.httpGetBodyToByte(bodyServer.URL)
	if got := string(body); got != "payload" {
		t.Fatalf("httpGetBodyToByte() = %q", got)
	}

	md.config.TotalNum = 3
	md.taskChannel = make(IntChannel, 3)
	md.publishDownloadTask()
	var got []int
	for v := range md.taskChannel {
		got = append(got, v)
	}
	if fmt.Sprint(got) != "[0 1 2]" {
		t.Fatalf("publishDownloadTask() = %v", got)
	}

	if reFind(len([]byte("https://example.com/a/b"))-1, []byte("https://example.com/a/b")) <= 0 {
		t.Fatal("reFind() returned invalid index")
	}
}

// TestDownloadConcurrentFailureNoPanic 验证多线程并发下载全部失败时，
// 不会因并发写入共享异常状态（原 errorMap 写入 / md.exception 裸写）而 panic 或产生 data race。
// 这是第 1 条修复的回归保护：错误累计达到致命阈值后，Download 返回 error 而非崩溃。
func TestDownloadConcurrentFailureNoPanic(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/playlist.m3u8":
			_, _ = fmt.Fprint(w, "#EXTM3U\n")
			for i := 0; i < 50; i++ {
				_, _ = fmt.Fprintf(w, "seg%d.ts\n", i)
			}
		default:
			// 所有分片请求都返回 500，触发多 goroutine 并发 HttpException
			http.Error(w, "server error", http.StatusInternalServerError)
		}
	}))
	defer server.Close()

	tmpDir := t.TempDir()
	md := NewDownloader().(*m3u8downloader)
	md.SetUrl(server.URL + "/playlist.m3u8")
	md.SetMovieName("fail-movie")
	md.SetSaveDirectory(tmpDir)
	md.SetNumOfThread(8)

	oldDelay := retryBaseDelay
	retryBaseDelay = 0
	t.Cleanup(func() { retryBaseDelay = oldDelay })

	err := md.Download()
	if err == nil {
		t.Fatal("Download() error = nil, want non-nil when all segments fail")
	}
}

func TestDownloadNoBarManySegmentsNoDeadlock(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/playlist.m3u8":
			_, _ = fmt.Fprint(w, "#EXTM3U\n")
			for i := 0; i < 30; i++ {
				_, _ = fmt.Fprintf(w, "seg%d.ts\n", i)
			}
		default:
			_, _ = w.Write([]byte("X"))
		}
	}))
	defer server.Close()

	tmpDir := t.TempDir()
	md := NewDownloader().(*m3u8downloader)
	md.SetUrl(server.URL + "/playlist.m3u8")
	md.SetMovieName("nobar")
	md.SetSaveDirectory(tmpDir)
	md.SetNumOfThread(2)
	md.SetIfShowTheBar(false)

	if err := md.Download(); err != nil {
		t.Fatalf("Download() error = %v", err)
	}
	if err := md.MergeFile(); err != nil {
		t.Fatalf("MergeFile() error = %v", err)
	}
	data, err := os.ReadFile(filepath.Join(tmpDir, "nobar.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 30 {
		t.Fatalf("merged length = %d, want 30", len(data))
	}
}

func TestDownloadEarlyFailureManySegmentsNoLeak(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/playlist.m3u8" {
			_, _ = fmt.Fprint(w, "#EXTM3U\n")
			for i := 0; i < 80; i++ {
				_, _ = fmt.Fprintf(w, "seg%d.ts\n", i)
			}
			return
		}
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer server.Close()

	tmpDir := t.TempDir()
	md := NewDownloader().(*m3u8downloader)
	md.SetUrl(server.URL + "/playlist.m3u8")
	md.SetMovieName("fail80")
	md.SetSaveDirectory(tmpDir)
	md.SetNumOfThread(4)
	md.SetIfShowTheBar(true)

	oldDelay := retryBaseDelay
	retryBaseDelay = 0
	t.Cleanup(func() { retryBaseDelay = oldDelay })

	if err := md.Download(); err == nil {
		t.Fatal("Download() error = nil, want non-nil")
	}
	if md.DefaultDownload() {
		t.Fatal("DefaultDownload() = true, want false")
	}
	if md.LastError() == nil {
		t.Fatal("LastError() = nil, want non-nil after DefaultDownload failure")
	}
}

func TestReFindNoSlash(t *testing.T) {
	if got := reFind(len("no-slash")-1, []byte("no-slash")); got != -1 {
		t.Fatalf("reFind(no-slash) = %d, want -1", got)
	}
	md := NewDownloader().(*m3u8downloader)
	md.SetUrl("no-slash")
	if md.config.noSuffixUrl != nil {
		t.Fatalf("noSuffixUrl = %q, want nil", md.config.noSuffixUrl)
	}
}

func TestBarMonotonicAndReaches100(t *testing.T) {
	bar := NewBar(10).(*__bar)
	var seen []float32
	bar.Setting().printFunc = func(_ []byte, percent float32, _, _ int64) {
		seen = append(seen, percent)
	}
	bar.Update(5)
	bar.Update(3) // out-of-order lower value should be ignored
	bar.Update(10)
	if len(seen) != 2 {
		t.Fatalf("updates emitted = %d (%v), want 2", len(seen), seen)
	}
	if seen[0] != 50 || seen[1] != 100 {
		t.Fatalf("percents = %v, want [50 100]", seen)
	}
}

func TestBarUpdateWithBytes(t *testing.T) {
	bar := NewBar(10).(*__bar)
	bar.UpdateWithBytes(5, 1024*1024)
	bar.UpdateWithBytes(10, 2*1024*1024)
	bar.Finish()
	if got := formatBytesPerSec(2 * 1024 * 1024); got != "2.0 MB/s" {
		t.Fatalf("formatBytesPerSec(2MB) = %q, want %q", got, "2.0 MB/s")
	}
	if got := formatBytesPerSec(1536); got != "1.5 KB/s" {
		t.Fatalf("formatBytesPerSec(1.5KB) = %q, want %q", got, "1.5 KB/s")
	}
	if got := formatETA(65 * 1e9); got != "01:05" {
		t.Fatalf("formatETA(65s) = %q, want %q", got, "01:05")
	}
	if got := formatETA(3665 * 1e9); got != "1:01:05" {
		t.Fatalf("formatETA(3665s) = %q, want %q", got, "1:01:05")
	}
}

