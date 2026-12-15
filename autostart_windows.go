package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

func startupVBS() string {
	return filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs\Startup`, "lsu-auto-network.vbs")
}

// pauseIfDoubleClicked 双击运行时控制台会立即关闭，这里等待回车
func pauseIfDoubleClicked() {
	k := syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleProcessList")
	var ids [4]uint32
	n, _, _ := k.Call(uintptr(unsafe.Pointer(&ids[0])), 4)
	if n == 1 {
		fmt.Print("\n按回车键退出...")
		fmt.Scanln()
	}
}

func hidden(cmd *exec.Cmd) *exec.Cmd {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd
}

func stopRunningDaemon() {
	hidden(exec.Command("taskkill", "/F", "/IM", "lsu-net.exe",
		"/FI", "PID ne "+strconv.Itoa(os.Getpid()))).Run()
}

func writeUTF16(path, s string) error {
	u := utf16.Encode([]rune(s))
	b := []byte{0xFF, 0xFE}
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	return os.WriteFile(path, b, 0o644)
}

func installAutostart() error {
	exe, err := installBinary()
	if err != nil {
		return err
	}
	vbs := fmt.Sprintf("CreateObject(\"WScript.Shell\").Run \"\"\"%s\"\" daemon\", 0, False\r\n",
		strings.ReplaceAll(exe, `"`, `""`))
	if err := os.MkdirAll(filepath.Dir(startupVBS()), 0o755); err != nil {
		return err
	}
	if err := writeUTF16(startupVBS(), vbs); err != nil {
		return err
	}
	// 立即在后台启动一次
	hidden(exec.Command("wscript.exe", startupVBS())).Start()
	fmt.Println("已添加到开机启动:", startupVBS())
	fmt.Println("运行日志:", filepath.Join(filepath.Dir(configPath()), "lsu-net.log"))
	return nil
}

func uninstallAutostart() error {
	os.Remove(startupVBS())
	stopRunningDaemon()
	fmt.Println("已移除开机自启")
	return nil
}
