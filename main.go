package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/term"
)

var version = "dev"

func usage() {
	fmt.Fprintf(os.Stderr, `LSU 校园网自动登录 %s

用法:
  lsu-net                 首次运行进入配置向导，之后运行则登录一次
  lsu-net setup           配置学号/密码/运营商，并设置开机自启
  lsu-net login [-wait N] 登录一次（最多等待网络就绪 N 秒，默认 60）
  lsu-net daemon          常驻运行，掉线自动重连（开机自启使用此模式）
  lsu-net status          查看当前网络状态
  lsu-net install         仅安装开机自启
  lsu-net uninstall       移除开机自启
  lsu-net version         显示版本

配置文件: %s
`, version, configPath())
}

func main() {
	log.SetFlags(log.Ldate | log.Ltime)
	cmd := ""
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "":
		if _, e := loadConfig(); e != nil {
			err = cmdSetup()
		} else {
			err = cmdLogin(60)
		}
		pauseIfDoubleClicked()
	case "setup":
		err = cmdSetup()
		pauseIfDoubleClicked()
	case "login":
		fs := flag.NewFlagSet("login", flag.ExitOnError)
		wait := fs.Int("wait", 60, "等待网络就绪的最长秒数")
		fs.Parse(os.Args[2:])
		err = cmdLogin(*wait)
	case "daemon", "run":
		err = cmdDaemon()
	case "status":
		err = cmdStatus()
	case "install":
		err = installAutostart()
	case "uninstall":
		err = uninstallAutostart()
	case "version", "-v", "--version":
		fmt.Println(version)
	case "help", "-h", "--help":
		usage()
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		log.Printf("错误: %v", err)
		os.Exit(1)
	}
}

func prompt(r *bufio.Reader, label, def string) string {
	if def != "" {
		fmt.Printf("%s [%s]: ", label, def)
	} else {
		fmt.Printf("%s: ", label)
	}
	s, _ := r.ReadString('\n')
	s = strings.TrimSpace(s)
	if s == "" {
		return def
	}
	return s
}

func cmdSetup() error {
	r := bufio.NewReader(os.Stdin)
	old, _ := loadConfig()
	if old == nil {
		old = &Config{Service: "移动", Interval: 30}
	}
	fmt.Println("=== LSU 校园网自动登录 配置向导 ===")
	c := &Config{Interval: old.Interval}
	c.Username = prompt(r, "学号", old.Username)

	fmt.Print("密码（输入时不显示")
	if old.Password != "" {
		fmt.Print("，直接回车保留原密码")
	}
	fmt.Print("）: ")
	if term.IsTerminal(int(os.Stdin.Fd())) {
		b, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println()
		if err != nil {
			return err
		}
		c.Password = strings.TrimSpace(string(b))
	} else {
		s, _ := r.ReadString('\n')
		c.Password = strings.TrimSpace(s)
	}
	if c.Password == "" {
		c.Password = old.Password
	}

	fmt.Println("运营商/服务:")
	def := 1
	for i, s := range services {
		fmt.Printf("  %d) %s\n", i+1, s.Show)
		if s.Name == old.Service {
			def = i + 1
		}
	}
	n, err := strconv.Atoi(prompt(r, "请选择", strconv.Itoa(def)))
	if err != nil || n < 1 || n > len(services) {
		n = def
	}
	c.Service = services[n-1].Name

	if c.Username == "" || c.Password == "" {
		return fmt.Errorf("学号和密码不能为空")
	}
	p, err := saveConfig(c)
	if err != nil {
		return fmt.Errorf("保存配置失败: %w", err)
	}
	fmt.Println("配置已保存到:", p)

	if a := strings.ToLower(prompt(r, "是否设置开机自启（掉线自动重连）? (Y/n)", "Y")); a == "y" || a == "yes" {
		if err := installAutostart(); err != nil {
			fmt.Println("设置开机自启失败:", err)
		}
	}
	fmt.Println("正在尝试登录...")
	return cmdLogin(15)
}

func cmdLogin(wait int) error {
	cfg, err := loadConfig()
	if err != nil {
		return fmt.Errorf("读取配置失败（请先运行 setup）: %w", err)
	}
	c := NewClient()
	deadline := time.Now().Add(time.Duration(wait) * time.Second)
	for {
		st, qs := c.Check()
		switch st {
		case StatusOnline:
			log.Println("已在线，无需登录")
			return nil
		case StatusNeedLogin:
			if err := c.Login(cfg, qs); err != nil {
				return err
			}
			log.Printf("登录成功（%s，%s）", cfg.Username, cfg.Service)
			return nil
		case StatusOffCampus:
			return ErrOffCampus
		}
		if time.Now().After(deadline) {
			return ErrNoNetwork
		}
		time.Sleep(3 * time.Second)
	}
}

func cmdStatus() error {
	switch st, _ := NewClient().Check(); st {
	case StatusOnline:
		fmt.Println("在线：可以访问互联网")
	case StatusNeedLogin:
		fmt.Println("未登录：已连接校园网，需要认证")
	case StatusOffCampus:
		fmt.Println("非校园网环境：不进行探测和认证")
	default:
		fmt.Println("网络不可用")
	}
	return nil
}

// setupDaemonLog 守护模式下同时把日志写到配置目录下的 lsu-net.log
func setupDaemonLog() {
	p := filepath.Join(filepath.Dir(configPath()), "lsu-net.log")
	if fi, err := os.Stat(p); err == nil && fi.Size() > 1<<20 {
		os.Rename(p, p+".old")
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	if os.Stdout != nil && term.IsTerminal(int(os.Stdout.Fd())) {
		log.SetOutput(io.MultiWriter(os.Stdout, f))
	} else {
		log.SetOutput(f)
	}
}

func cmdDaemon() error {
	setupDaemonLog()
	cfg, err := loadConfig()
	if err != nil {
		return fmt.Errorf("读取配置失败（请先运行 setup）: %w", err)
	}
	log.Printf("守护模式启动，检测间隔 %d 秒", cfg.Interval)
	c := NewClient()
	interval := time.Duration(cfg.Interval) * time.Second
	backoff := time.Duration(0)
	last := Status(-1)
	for {
		st, qs := c.Check()
		if st != last {
			switch st {
			case StatusOnline:
				log.Println("状态: 在线")
			case StatusNeedLogin:
				log.Println("状态: 需要认证")
			case StatusNoNetwork:
				log.Println("状态: 网络不可用，等待中")
			case StatusOffCampus:
				log.Println("状态: 非校园网环境，暂停探测")
			}
			last = st
		}
		sleep := interval
		if st == StatusNeedLogin {
			if err := c.Login(cfg, qs); err != nil {
				// 失败后逐步退避，避免频繁尝试导致账号被锁
				if backoff == 0 {
					backoff = 10 * time.Second
				} else if backoff < 10*time.Minute {
					backoff *= 2
				}
				log.Printf("登录失败: %v，%v 后重试", err, backoff)
				sleep = backoff
			} else {
				log.Println("登录成功")
				backoff = 0
				last = StatusOnline
			}
		} else if st == StatusNoNetwork {
			sleep = min(interval, 5*time.Second)
		} else if st == StatusOffCampus {
			sleep = max(interval, 10*time.Second)
		}
		time.Sleep(sleep)
	}
}
