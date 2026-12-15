package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
)

const appName = "lsu-auto-network"

// appDataDir 程序安装目录（自启动使用这里的副本，下载目录可随意删除）
func appDataDir() string {
	switch runtime.GOOS {
	case "windows":
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			return filepath.Join(d, appName)
		}
	case "darwin":
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, "Library", "Application Support", appName)
		}
	default:
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, ".local", "bin")
		}
	}
	d, _ := os.UserConfigDir()
	return filepath.Join(d, appName)
}

func selfPath() (string, error) {
	p, err := os.Executable()
	if err != nil {
		return "", err
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return filepath.Abs(p)
}

// installBinary 把当前程序复制到固定目录，返回目标路径
func installBinary() (string, error) {
	src, err := selfPath()
	if err != nil {
		return "", err
	}
	name := "lsu-net"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	dir := appDataDir()
	dst := filepath.Join(dir, name)
	if same, _ := filepath.Abs(dst); same == src {
		return dst, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	stopRunningDaemon()
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return "", err
	}
	out.Close()
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return "", fmt.Errorf("复制程序失败（旧版本可能仍在运行）: %w", err)
	}
	fmt.Println("程序已安装到:", dst)
	return dst, nil
}
