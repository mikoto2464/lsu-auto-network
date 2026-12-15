package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

type Config struct {
	Username string `json:"username"` // 学号
	Password string `json:"password"` // 校园网密码
	// 运营商/服务：移动、电信、联通、default(教职工)、xiaonei(仅校内网)
	Service string `json:"service"`
	// 守护模式下的检测间隔（秒）
	Interval int `json:"interval"`
}

var services = []struct{ Name, Show string }{
	{"移动", "中国移动校园宽带"},
	{"电信", "中国电信校园宽带"},
	{"联通", "中国联通校园宽带"},
	{"default", "教学与办公登录(教职工)"},
	{"xiaonei", "仅校内网(无互联网)"},
}

// configPath 优先使用程序同目录下的 config.json（便携模式），否则使用用户配置目录
func configPath() string {
	if p := os.Getenv("LSU_NET_CONFIG"); p != "" {
		return p
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), "config.json")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "lsu-auto-network", "config.json")
}

func loadConfig() (*Config, error) {
	b, err := os.ReadFile(configPath())
	if err != nil {
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	if c.Username == "" || c.Password == "" {
		return nil, errors.New("配置中缺少学号或密码")
	}
	if c.Service == "" {
		c.Service = "移动"
	}
	if c.Interval <= 0 {
		c.Interval = 30
	}
	return &c, nil
}

func saveConfig(c *Config) (string, error) {
	p := configPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return "", err
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	return p, os.WriteFile(p, b, 0o600)
}
