//go:build !windows

package main

import (
	"errors"
	"os/exec"
	"runtime"
)

func readClipboard() (string, error) {
	var candidates [][]string
	if runtime.GOOS == "darwin" {
		candidates = [][]string{{"pbpaste"}}
	} else {
		candidates = [][]string{
			{"wl-paste", "--no-newline"},
			{"xclip", "-o", "-selection", "clipboard"},
			{"xsel", "--clipboard", "--output"},
		}
	}

	for _, args := range candidates {
		path, err := exec.LookPath(args[0])
		if err != nil {
			continue
		}
		out, err := exec.Command(path, args[1:]...).Output()
		if err != nil {
			continue
		}
		return string(out), nil
	}
	return "", errors.New("未找到可用的剪贴板读取工具（Linux 可安装 wl-clipboard / xclip / xsel）")
}
