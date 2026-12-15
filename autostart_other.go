//go:build !linux && !darwin && !windows

package main

import "errors"

func pauseIfDoubleClicked() {}
func stopRunningDaemon()    {}
func installAutostart() error {
	return errors.New("当前系统不支持自动设置开机自启，请手动将 `lsu-net daemon` 加入启动项")
}
func uninstallAutostart() error { return nil }
