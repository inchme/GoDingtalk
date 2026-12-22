package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const windowsFFmpegZipURL = "https://www.gyan.dev/ffmpeg/builds/ffmpeg-release-essentials.zip"

func extractFFmpegFromZip(r io.ReaderAt, size int64, destPath string) error {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return fmt.Errorf("解析 FFmpeg 压缩包失败: %w", err)
	}

	targetName := "ffmpeg"
	if strings.HasSuffix(strings.ToLower(destPath), ".exe") {
		targetName = "ffmpeg.exe"
	}

	var matched *zip.File
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		base := strings.ToLower(filepath.Base(strings.ReplaceAll(f.Name, "\\", "/")))
		if base == targetName {
			matched = f
			break
		}
	}
	if matched == nil {
		return fmt.Errorf("压缩包中未找到 %s", targetName)
	}

	rc, err := matched.Open()
	if err != nil {
		return fmt.Errorf("读取压缩包中的 %s 失败: %w", targetName, err)
	}
	defer rc.Close()

	if dir := filepath.Dir(destPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("创建 FFmpeg 目标目录失败: %w", err)
		}
	}

	partPath := destPath + ".part"
	outFile, err := os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}
	_, copyErr := io.Copy(outFile, rc)
	closeErr := outFile.Close()
	if copyErr != nil {
		_ = os.Remove(partPath)
		return fmt.Errorf("解压 %s 失败: %w", targetName, copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(partPath)
		return fmt.Errorf("写入 %s 失败: %w", targetName, closeErr)
	}
	_ = os.Chmod(partPath, 0755)
	if err := os.Rename(partPath, destPath); err != nil {
		_ = os.Remove(partPath)
		return fmt.Errorf("保存 %s 失败: %w", targetName, err)
	}
	return nil
}

func downloadPortableFFmpeg(out io.Writer, urlStr, destPath string, client *http.Client) error {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Minute}
	}
	fmt.Fprintf(out, "正在下载便携版 FFmpeg: %s\n", urlStr)
	resp, err := client.Get(urlStr)
	if err != nil {
		return fmt.Errorf("下载 FFmpeg 失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载 FFmpeg 失败(HTTP %d)", resp.StatusCode)
	}

	tmpFile, err := os.CreateTemp("", "godingtalk-ffmpeg-*.zip")
	if err != nil {
		return fmt.Errorf("创建临时压缩包失败: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	var written int64
	lastReportMB := int64(-1)
	buf := make([]byte, 64*1024)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, writeErr := tmpFile.Write(buf[:n]); writeErr != nil {
				_ = tmpFile.Close()
				return fmt.Errorf("保存 FFmpeg 压缩包失败: %w", writeErr)
			}
			written += int64(n)
			mb := written / (1024 * 1024)
			if mb >= lastReportMB+5 || (resp.ContentLength > 0 && written == resp.ContentLength) {
				lastReportMB = mb
				if resp.ContentLength > 0 {
					fmt.Fprintf(out, "\r下载进度: %.1f / %.1f MB", float64(written)/(1024*1024), float64(resp.ContentLength)/(1024*1024))
				} else {
					fmt.Fprintf(out, "\r已下载: %.1f MB", float64(written)/(1024*1024))
				}
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			_ = tmpFile.Close()
			return fmt.Errorf("读取 FFmpeg 下载流失败: %w", readErr)
		}
	}
	fmt.Fprintln(out)
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("关闭临时压缩包失败: %w", err)
	}

	zipFile, err := os.Open(tmpPath)
	if err != nil {
		return fmt.Errorf("打开临时压缩包失败: %w", err)
	}
	defer zipFile.Close()

	info, err := zipFile.Stat()
	if err != nil {
		return fmt.Errorf("读取临时压缩包信息失败: %w", err)
	}

	fmt.Fprintf(out, "正在解压 ffmpeg 到: %s\n", destPath)
	if err := extractFFmpegFromZip(zipFile, info.Size(), destPath); err != nil {
		return err
	}
	fmt.Fprintln(out, "FFmpeg 安装完成！")
	return nil
}

func installFFmpegInteractive(out io.Writer) error {
	switch runtime.GOOS {
	case "windows":
		if wingetPath, err := exec.LookPath("winget"); err == nil {
			fmt.Fprintln(out, "正在尝试通过 winget 安装 FFmpeg...")
			cmd := exec.Command(wingetPath, "install", "--id", "Gyan.FFmpeg", "-e", "--accept-source-agreements", "--accept-package-agreements")
			cmd.Stdout = out
			cmd.Stderr = out
			if runErr := cmd.Run(); runErr == nil {
				if _, findErr := findFFmpeg(); findErr == nil {
					fmt.Fprintln(out, "FFmpeg 已通过 winget 安装成功！")
					return nil
				}
				fmt.Fprintln(out, "winget 安装已完成，但当前会话尚未刷新 PATH，继续下载便携版 ffmpeg.exe 到程序同目录...")
			} else {
				fmt.Fprintf(out, "winget 安装失败 (%v)，尝试下载便携版 ffmpeg.exe 到程序同目录...\n", runErr)
			}
		} else {
			fmt.Fprintln(out, "未检测到 winget，正在下载便携版 ffmpeg.exe 到程序同目录...")
		}

		exePath, err := executablePath()
		if err != nil {
			return fmt.Errorf("无法定位程序目录: %w", err)
		}
		destPath := filepath.Join(filepath.Dir(exePath), "ffmpeg.exe")
		client := &http.Client{Timeout: 10 * time.Minute}
		if err := downloadPortableFFmpeg(out, windowsFFmpegZipURL, destPath, client); err != nil {
			return err
		}
		if _, err := findFFmpeg(); err != nil {
			return fmt.Errorf("下载完成但仍未检测到 ffmpeg: %w", err)
		}
		return nil

	case "darwin":
		if brewPath, err := exec.LookPath("brew"); err == nil {
			fmt.Fprintln(out, "正在尝试通过 Homebrew 安装 FFmpeg...")
			cmd := exec.Command(brewPath, "install", "ffmpeg")
			cmd.Stdout = out
			cmd.Stderr = out
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("Homebrew 安装失败: %w（可手动执行: brew install ffmpeg）", err)
			}
			return nil
		}
		return errors.New("请先安装 Homebrew，然后执行: brew install ffmpeg")

	default:
		return errors.New("请使用系统包管理器安装 FFmpeg，例如: sudo apt install -y ffmpeg（Ubuntu/Debian）或 sudo dnf install -y ffmpeg（Fedora）")
	}
}
