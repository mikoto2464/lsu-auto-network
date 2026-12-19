package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	// 未认证时访问该地址会被网关劫持，返回跳转到认证页的脚本
	probeURL = "http://123.123.123.123/"
	// 外网连通性检测地址（返回 204）
	internetCheckURL = "http://connect.rom.miui.com/generate_204"
	portalHost       = "login.lsu.edu.cn"
	portalBase       = "https://" + portalHost + ":8443/eportal/"
	userAgent        = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36"
)

var (
	ErrNoNetwork     = errors.New("网络不可用（未连接校园网或网卡尚未就绪）")
	ErrOffCampus     = errors.New("当前不在校园网环境，不进行认证")
	portalLinkRegexp = regexp.MustCompile(`https?://[^'"\s]+/eportal/index\.jsp\?([^'"\s]+)`)
)

type Status int

const (
	StatusOnline    Status = iota // 已可访问外网
	StatusNeedLogin               // 被认证网关拦截
	StatusNoNetwork               // 网络不可达
	StatusOffCampus               // 非校园网环境，不探测也不登录
)

type Client struct {
	http *http.Client
}

// 学校认证服务器只支持 RSA 密钥交换的旧套件（TLS_RSA_WITH_AES_128_CBC_SHA/SHA256），
// Go 1.22 起默认不再启用这些套件，需要显式加入，否则握手失败。证书校验保持开启。
func portalTLSConfig() *tls.Config {
	var suites []uint16
	for _, cs := range tls.CipherSuites() {
		suites = append(suites, cs.ID)
	}
	suites = append(suites,
		tls.TLS_RSA_WITH_AES_128_GCM_SHA256,
		tls.TLS_RSA_WITH_AES_256_GCM_SHA384,
		tls.TLS_RSA_WITH_AES_128_CBC_SHA256,
		tls.TLS_RSA_WITH_AES_128_CBC_SHA,
		tls.TLS_RSA_WITH_AES_256_CBC_SHA,
	)
	return &tls.Config{MinVersion: tls.VersionTLS12, CipherSuites: suites}
}

func NewClient() *Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = portalTLSConfig()
	return &Client{http: &http.Client{
		Transport: tr,
		Timeout:   8 * time.Second,
		// 不自动跟随跳转，方便识别网关劫持
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *Client) get(u string, timeout time.Duration) (*http.Response, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp, string(b), nil
}

// checkTimeout 状态检测单个请求的超时，检测要快，登录请求仍使用 8 秒超时
const checkTimeout = 2 * time.Second

// onCampus 通过解析认证服务器域名判断是否处于校园网：校内 DNS 会解析到内网地址，
// 校外解析失败或得到公网地址。DNS 本身不可用时返回 ok=false（网络尚未就绪）。
func onCampus() (campus, ok bool) {
	ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, portalHost)
	if err != nil {
		var dnsErr *net.DNSError
		if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
			return false, true // 域名在当前网络不存在，肯定不是校园网
		}
		return false, false
	}
	for _, a := range addrs {
		if a.IP.IsPrivate() {
			return true, true
		}
	}
	return false, true
}

// Check 检测当前网络状态；需要登录时返回认证页的 queryString。
// 先确认处于校园网（非校园网直接返回，不发起任何探测），
// 再查外网（在线时一个请求就能确认，通常几十毫秒），失败才去访问认证网关。
func (c *Client) Check() (Status, string) {
	if campus, ok := onCampus(); !ok {
		return StatusNoNetwork, ""
	} else if !campus {
		return StatusOffCampus, ""
	}
	resp, _, err := c.get(internetCheckURL, checkTimeout)
	if err == nil && resp.StatusCode == http.StatusNoContent {
		return StatusOnline, ""
	}
	if err == nil {
		// 有响应但不是 204，可能被网关劫持
		if m := portalLinkRegexp.FindStringSubmatch(resp.Header.Get("Location")); m != nil {
			return StatusNeedLogin, m[1]
		}
	}
	resp, body, err := c.get(probeURL, checkTimeout)
	if err == nil {
		if m := portalLinkRegexp.FindStringSubmatch(body + " " + resp.Header.Get("Location")); m != nil {
			return StatusNeedLogin, m[1]
		}
	}
	return StatusNoNetwork, ""
}

func (c *Client) postForm(method string, form string, referer string) (map[string]any, error) {
	req, _ := http.NewRequest("POST", portalBase+"InterFace.do?method="+method, strings.NewReader(form))
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
	req.Header.Set("Referer", referer)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("%s 返回无法解析: %.200s", method, string(b))
	}
	return out, nil
}

// encodeURIComponent 与浏览器行为一致
func encodeURIComponent(s string) string {
	e := url.QueryEscape(s)
	e = strings.ReplaceAll(e, "+", "%20")
	for _, r := range []string{"!", "'", "(", ")", "*"} {
		e = strings.ReplaceAll(e, url.QueryEscape(r), r)
	}
	return e
}

// encryptPassword 复刻 AuthInterFace.js 中的 encryptedPassword：
// 明文为 "密码>mac"，反转后用 RSAUtils（无填充、小端分块）加密，结果为小写十六进制，多个分块以空格分隔。
func encryptPassword(plain, exponentHex, modulusHex string) (string, error) {
	e, ok1 := new(big.Int).SetString(exponentHex, 16)
	n, ok2 := new(big.Int).SetString(modulusHex, 16)
	if !ok1 || !ok2 {
		return "", errors.New("RSA 公钥格式错误")
	}
	// RSAUtils: chunkSize = 2 * biHighIndex(m)（16 位一个 digit）
	digits := (n.BitLen() + 15) / 16
	chunk := 2 * (digits - 1)
	// 反转字符串后按字节小端组装 == 原字符串按大端组装，这里直接按反转后的规则实现
	runes := []rune(plain)
	for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
		runes[i], runes[j] = runes[j], runes[i]
	}
	data := make([]byte, 0, len(runes))
	for _, r := range runes {
		data = append(data, byte(r)) // JS 中为 charCodeAt，学号/密码一般为 ASCII
	}
	for len(data)%chunk != 0 {
		data = append(data, 0)
	}
	var parts []string
	for i := 0; i < len(data); i += chunk {
		block := data[i : i+chunk]
		le := make([]byte, len(block))
		for k := range block {
			le[len(block)-1-k] = block[k]
		}
		m := new(big.Int).SetBytes(le)
		c := new(big.Int).Exp(m, e, n)
		h := c.Text(16)
		if pad := len(h) % 4; pad != 0 { // biToHex 每个 digit 输出 4 位
			h = strings.Repeat("0", 4-pad) + h
		}
		parts = append(parts, h)
	}
	return strings.Join(parts, " "), nil
}

// Login 执行一次完整的认证流程
func (c *Client) Login(cfg *Config, queryString string) error {
	referer := portalBase + "index.jsp?" + queryString

	info, err := c.postForm("pageInfo", "queryString="+url.QueryEscape(queryString), referer)
	if err != nil {
		return fmt.Errorf("获取认证页信息失败: %w", err)
	}

	password := cfg.Password
	encrypt := "false"
	if s, _ := info["passwordEncrypt"].(string); s == "true" {
		exp, _ := info["publicKeyExponent"].(string)
		mod, _ := info["publicKeyModulus"].(string)
		mac := "111111111"
		if q, err := url.ParseQuery(queryString); err == nil && q.Get("mac") != "" {
			mac = q.Get("mac")
		}
		password, err = encryptPassword(cfg.Password+">"+mac, exp, mod)
		if err != nil {
			return err
		}
		encrypt = "true"
	}

	enc2 := func(s string) string { return encodeURIComponent(encodeURIComponent(s)) }
	form := strings.Join([]string{
		"userId=" + enc2(cfg.Username),
		"password=" + enc2(password),
		"service=" + enc2(cfg.Service),
		"queryString=" + enc2(queryString),
		"operatorPwd=",
		"operatorUserId=",
		"validcode=",
		"passwordEncrypt=" + enc2(encrypt),
	}, "&")

	res, err := c.postForm("login", form, referer)
	if err != nil {
		return fmt.Errorf("登录请求失败: %w", err)
	}
	if r, _ := res["result"].(string); r == "success" {
		return nil
	}
	msg, _ := res["message"].(string)
	if msg == "" {
		msg = "未知错误"
	}
	return fmt.Errorf("认证失败: %s", msg)
}
