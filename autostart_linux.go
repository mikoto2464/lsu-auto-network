package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const unitName = "lsu-auto-network.service"

func pauseIfDoubleClicked() {}

func userConfigDir() string {
	d, _ := os.UserConfigDir()
	return d
}

func unitPath() string { return filepath.Join(userConfigDir(), "systemd", "user", unitName) }
func desktopPath() string {
	return filepath.Join(userConfigDir(), "autostart", "lsu-auto-network.desktop")
}

func hasSystemdUser() bool {
	return exec.Command("systemctl", "--user", "show-environment").Run() == nil
}

func stopRunningDaemon() {
	if hasSystemdUser() {
		exec.Command("systemctl", "--user", "stop", unitName).Run()
	}
}

func installAutostart() error {
	exe, err := installBinary()
	if err != nil {
		return err
	}
	if hasSystemdUser() {
		unit := fmt.Sprintf(`[Unit]
Description=LSU 校园网自动登录
Wants=network-online.target
After=network-online.target

[Service]
ExecStart="%s" daemon
Restart=always
RestartSec=10

[Install]
WantedBy=default.target
`, exe)
		if err := os.MkdirAll(filepath.Dir(unitPath()), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(unitPath(), []byte(unit), 0o644); err != nil {
			return err
		}
		exec.Command("systemctl", "--user", "daemon-reload").Run()
		if out, err := exec.Command("systemctl", "--user", "enable", "--now", unitName).CombinedOutput(); err != nil {
			return fmt.Errorf("启用 systemd 用户服务失败: %v %s", err, strings.TrimSpace(string(out)))
		}
		exec.Command("systemctl", "--user", "restart", unitName).Run()
		// 开启 linger 后无需登录桌面，开机即运行
		if u := os.Getenv("USER"); u != "" {
			if exec.Command("loginctl", "enable-linger", u).Run() == nil {
				fmt.Println("已开启 linger：开机后无需登录即可自动联网")
			}
		}
		fmt.Println("已安装 systemd 用户服务:", unitPath())
		fmt.Println("查看日志: journalctl --user -u", unitName, "-f")
		return nil
	}
	// 无 systemd 时退回 XDG 桌面自启动
	desktop := fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=LSU 校园网自动登录
Exec="%s" daemon
Terminal=false
X-GNOME-Autostart-enabled=true
`, exe)
	if err := os.MkdirAll(filepath.Dir(desktopPath()), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(desktopPath(), []byte(desktop), 0o644); err != nil {
		return err
	}
	exec.Command(exe, "daemon").Start()
	fmt.Println("已添加桌面自启动:", desktopPath())
	return nil
}

func uninstallAutostart() error {
	if hasSystemdUser() {
		exec.Command("systemctl", "--user", "disable", "--now", unitName).Run()
		exec.Command("systemctl", "--user", "daemon-reload").Run()
	}
	os.Remove(unitPath())
	os.Remove(desktopPath())
	exec.Command("pkill", "-f", "lsu-net daemon").Run()
	fmt.Println("已移除开机自启")
	return nil
}
