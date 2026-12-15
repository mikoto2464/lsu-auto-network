#!/bin/sh
# 一键配置：输入学号/密码/运营商，并设置开机自启
cd "$(dirname "$0")" || exit 1
chmod +x ./lsu-net 2>/dev/null
# macOS 去除下载隔离标记
[ "$(uname)" = "Darwin" ] && xattr -d com.apple.quarantine ./lsu-net 2>/dev/null
exec ./lsu-net setup
