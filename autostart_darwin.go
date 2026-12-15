package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

const agentLabel = "cn.edu.lsu.autonetwork"

func pauseIfDoubleClicked() {}

func plistPath() string {
	h, _ := os.UserHomeDir()
	return filepath.Join(h, "Library", "LaunchAgents", agentLabel+".plist")
}

func stopRunningDaemon() {
	exec.Command("launchctl", "unload", plistPath()).Run()
}

func installAutostart() error {
	exe, err := installBinary()
	if err != nil {
		return err
	}
	exec.Command("xattr", "-d", "com.apple.quarantine", exe).Run()
	logDir := filepath.Dir(configPath())
	os.MkdirAll(logDir, 0o700)
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>%s</string>
  <key>ProgramArguments</key>
  <array><string>%s</string><string>daemon</string></array>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>StandardErrorPath</key><string>%s</string>
</dict>
</plist>
`, agentLabel, exe, filepath.Join(logDir, "stderr.log"))
	if err := os.MkdirAll(filepath.Dir(plistPath()), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(plistPath(), []byte(plist), 0o644); err != nil {
		return err
	}
	exec.Command("launchctl", "unload", plistPath()).Run()
	if out, err := exec.Command("launchctl", "load", "-w", plistPath()).CombinedOutput(); err != nil {
		return fmt.Errorf("launchctl load 失败: %v %s", err, out)
	}
	fmt.Println("已安装 LaunchAgent:", plistPath())
	return nil
}

func uninstallAutostart() error {
	exec.Command("launchctl", "unload", "-w", plistPath()).Run()
	os.Remove(plistPath())
	fmt.Println("已移除开机自启")
	return nil
}
