package proxyenv

import (
	"net/url"
	"testing"
)

func TestWindowsProxyList(t *testing.T) {
	for _, tc := range []struct{ target, list, bypass, want string }{
		{"https://example.com", "127.0.0.1:7897", "", "http://127.0.0.1:7897"},
		{"https://example.com", "http=one:80;https=two:81", "", "http://two:81"},
		{"http://example.com", "http=one:80;https=two:81", "", "http://one:80"},
		{"https://example.com", "http=one:80", "", ""},
		{"https://example.com", "socks=one:1080", "", "socks5://one:1080"},
		{"https://private.example.com", "one:80", "*.example.com;<local>", ""},
		{"http://nas", "one:80", "<local>", ""},
		{"http://127.0.0.1:8080", "one:80", "", ""},
		{"http://10.2.3.4", "one:80", "10.0.0.0/8", ""},
	} {
		target, _ := url.Parse(tc.target)
		got, err := proxyListURL(target, tc.list, tc.bypass)
		if err != nil {
			t.Fatal(err)
		}
		value := ""
		if got != nil {
			value = got.String()
		}
		if value != tc.want {
			t.Fatalf("%+v: got %s", tc, value)
		}
	}
}

func TestMacSystemProxy(t *testing.T) {
	target, _ := url.Parse("https://example.com")
	raw := "<dictionary> {\n HTTPSEnable : 1\n HTTPSProxy : 127.0.0.1\n HTTPSPort : 7897\n ExceptionsList : <array> {\n 0 : *.local\n }\n}"
	got, err := macSystemProxy(target, raw)
	if err != nil || got.String() != "http://127.0.0.1:7897" {
		t.Fatalf("%v %v", got, err)
	}
	target, _ = url.Parse("http://nas.local")
	if got, err = macSystemProxy(target, raw); got != nil || err != nil {
		t.Fatalf("%v %v", got, err)
	}
	target, _ = url.Parse("https://example.com")
	if _, err = macSystemProxy(target, "ProxyAutoConfigEnable : 1"); err == nil {
		t.Fatal("unsupported PAC must be reported")
	}
}
