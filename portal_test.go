package main

import "testing"

// 期望值由学校认证页原版 security.js（RSAUtils）计算得到
func TestEncryptPasswordMatchesPortalJS(t *testing.T) {
	const mod = "94dd2a8675fb779e6b9f7103698634cd400f27a154afa67af6166a43fc26417222a79506d34cacc7641946abda1785b7acf9910ad6a0978c91ec84d40b71d2891379af19ffb333e7517e390bd26ac312fe940c340466b4a5d4af1d65c3b5944078f96a1a51a5a53e4bc302818b7c9f63c4a1b07bd7d874cef1c3d4b2f5eb7871"
	got, err := encryptPassword("test123>111111111", "10001", mod)
	if err != nil {
		t.Fatal(err)
	}
	const want = "20987499c03e4a9b6408f3029a2226fc5d7f3b8689ba389fe2fb2494615707447f5a17928bf2cb30433dbfbcbad59a84ffef8f138912695febb43cc90f28733c5b2f250dda1717523e633c7a390df5bd845e2a5e3fb76d0c4ec64629780042b885aa55bc9f10e5a6488860bb0649f3e7445e663d75c0124824efb7fbca852fdf"
	if got != want {
		t.Fatalf("got %s\nwant %s", got, want)
	}
}

func TestPortalLinkRegexp(t *testing.T) {
	body := "<script>top.self.location.href='https://login.lsu.edu.cn:8443/eportal/index.jsp?wlanuserip=a&mac=b&t=wireless-v2'</script>"
	m := portalLinkRegexp.FindStringSubmatch(body)
	if m == nil || m[1] != "wlanuserip=a&mac=b&t=wireless-v2" {
		t.Fatalf("unexpected match: %v", m)
	}
}

func TestEncodeURIComponent(t *testing.T) {
	if got := encodeURIComponent("移动 a=b&c"); got != "%E7%A7%BB%E5%8A%A8%20a%3Db%26c" {
		t.Fatal(got)
	}
}
