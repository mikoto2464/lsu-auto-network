# LSU 校园网自动登录

丽水学院校园网（锐捷 ePortal，`login.lsu.edu.cn`）自动认证工具。开机自动登录、掉线自动重连，不用再每次打开浏览器。

- 单文件、无依赖，支持 Windows / Linux / macOS（以及 ARM、MIPS 路由器等）
- 密码按认证页相同的方式 RSA 加密后提交
- 账号密码只保存在本机配置文件中，不会上传到任何地方

## 下载

到 [Releases](../../releases/latest) 下载对应系统的压缩包：

| 系统 | 文件 |
| --- | --- |
| Windows 10/11（大多数电脑） | `lsu-net_windows_amd64.zip` |
| Windows ARM | `lsu-net_windows_arm64.zip` |
| macOS Apple 芯片（M1/M2/M3/M4…） | `lsu-net_darwin_arm64.tar.gz` |
| macOS Intel | `lsu-net_darwin_amd64.tar.gz` |
| Linux x86_64 | `lsu-net_linux_amd64.tar.gz` |
| 树莓派 / ARM64 Linux | `lsu-net_linux_arm64.tar.gz` |
| OpenWrt 路由器（MIPS） | `lsu-net_linux_mipsle.tar.gz` / `lsu-net_linux_mips.tar.gz` |

## 使用

### Windows

1. 解压压缩包
2. 双击 `install.bat`
3. 按提示输入学号、密码，选择运营商（如中国移动），回车确认开机自启

完成后程序会被复制到 `%LOCALAPPDATA%\lsu-auto-network\`，并在“启动”文件夹里添加一个隐藏窗口的启动脚本。之后每次开机都会在后台自动登录，掉线会自动重连。解压出来的文件夹可以删除。

> 如果 SmartScreen 提示“已保护你的电脑”，点击“更多信息 → 仍要运行”。

### macOS / Linux

```sh
tar xzf lsu-net_*.tar.gz
cd lsu-net_*/
./install.sh
```

- **Linux**：安装到 `~/.local/bin/lsu-net`，并注册 systemd 用户服务 `lsu-auto-network.service`（会尝试开启 linger，开机后不登录桌面也能联网）。没有 systemd 时会改用桌面自启动。
  查看日志：`journalctl --user -u lsu-auto-network -f`
- **macOS**：安装到 `~/Library/Application Support/lsu-auto-network/`，并注册 LaunchAgent `cn.edu.lsu.autonetwork`。

## 命令

```
lsu-net                 首次运行进入配置向导，之后运行则登录一次
lsu-net setup           配置学号/密码/运营商，并设置开机自启
lsu-net login [-wait N] 登录一次（最多等待网络就绪 N 秒）
lsu-net daemon          常驻运行，掉线自动重连
lsu-net status          查看当前网络状态
lsu-net install         仅安装开机自启
lsu-net uninstall       移除开机自启
```

## 配置文件

`setup` 会生成 `config.json`（权限 600）：

| 系统 | 路径 |
| --- | --- |
| Windows | `%APPDATA%\lsu-auto-network\config.json` |
| Linux | `~/.config/lsu-auto-network/config.json` |
| macOS | `~/Library/Application Support/lsu-auto-network/config.json` |

如果程序同目录下有 `config.json`，会优先使用（便携模式）。也可以用环境变量 `LSU_NET_CONFIG` 指定路径。

```json
{
  "username": "你的学号",
  "password": "你的密码",
  "service": "移动",
  "interval": 30
}
```

`service` 可选：`移动`、`电信`、`联通`、`default`（教学与办公/教职工）、`xiaonei`（仅校内网）。
`interval` 是常驻模式下检测掉线的间隔秒数（默认 30，最小 1）。在线时每次检测只发一个很小的请求，通常几十毫秒完成。

不在校园网时（`login.lsu.edu.cn` 无法解析到校内地址，例如在家、宿舍外或使用其他 Wi-Fi），程序不会发起任何探测和登录请求，只每隔至少 10 秒检查一次是否回到了校园网。

守护模式的日志写在配置文件同目录下的 `lsu-net.log`。

## 卸载

运行 `uninstall.bat` / `./uninstall.sh`（或 `lsu-net uninstall`），然后删除上面的配置目录和安装目录即可。

## 原理

0. 解析 `login.lsu.edu.cn`，只有解析到内网地址（说明在校园网内）才继续，否则什么也不做
1. 访问 `http://123.123.123.123/`：未认证时网关会返回跳转到 `login.lsu.edu.cn:8443/eportal/index.jsp?...` 的脚本，从中取出 `queryString`
2. `POST InterFace.do?method=pageInfo` 获取 RSA 公钥
3. 按认证页 `AuthInterFace.js` 的逻辑，把 `密码>mac` 反转后用 RSA（无填充）加密
4. `POST InterFace.do?method=login` 提交学号、加密后的密码和运营商

## 自行编译

```sh
go build -o lsu-net .
```

推送 `v*` 标签后 GitHub Actions 会自动交叉编译所有平台并发布 Release。
