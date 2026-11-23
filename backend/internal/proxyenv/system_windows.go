package proxyenv

import (
	"fmt"
	"net/http"
	"net/url"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	winhttp        = windows.NewLazySystemDLL("winhttp.dll")
	getIEProxy     = winhttp.NewProc("WinHttpGetIEProxyConfigForCurrentUser")
	getProxyForURL = winhttp.NewProc("WinHttpGetProxyForUrl")
	openSession    = winhttp.NewProc("WinHttpOpen")
	closeSession   = winhttp.NewProc("WinHttpCloseHandle")
	setTimeouts    = winhttp.NewProc("WinHttpSetTimeouts")
	globalFree     = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalFree")
)

type windowsProxyConfig struct {
	AutoDetect    uint32
	AutoConfigURL *uint16
	Proxy         *uint16
	Bypass        *uint16
}

type autoProxyOptions struct {
	Flags           uint32
	AutoDetectFlags uint32
	AutoConfigURL   *uint16
	ReservedPointer uintptr
	Reserved        uint32
	AutoLogon       uint32
}

type windowsProxyInfo struct {
	AccessType uint32
	Proxy      *uint16
	Bypass     *uint16
}

func freeWindowsString(p *uint16) {
	if p != nil {
		globalFree.Call(uintptr(unsafe.Pointer(p)))
	}
}

// Read the Server account's Internet Options, including PAC/WPAD and bypass rules.
// No registry writes or changes to the user's system configuration are performed.
func platformSystemProxy(req *http.Request) (*url.URL, error) {
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
	var cfg windowsProxyConfig
	ok, _, err := getIEProxy.Call(uintptr(unsafe.Pointer(&cfg)))
	if ok == 0 {
		return nil, fmt.Errorf("read Windows system proxy: %w", err)
	}
	defer freeWindowsString(cfg.AutoConfigURL)
	defer freeWindowsString(cfg.Proxy)
	defer freeWindowsString(cfg.Bypass)
	if cfg.AutoConfigURL != nil || cfg.AutoDetect != 0 {
		proxy, autoErr := resolveWindowsAutoProxy(req, cfg)
		if autoErr == nil {
			return proxy, nil
		}
		// An explicitly configured PAC failure must be visible, not silently bypassed.
		if cfg.AutoConfigURL != nil {
			return nil, autoErr
		}
		// WPAD is commonly enabled on networks with no discovery service.
		// ERROR_WINHTTP_AUTODETECTION_FAILED falls back to the static settings.
		if autoErr != windows.Errno(12180) {
			return nil, autoErr
		}
	}
	return proxyListURL(req.URL, windows.UTF16PtrToString(cfg.Proxy), windows.UTF16PtrToString(cfg.Bypass))
}

func resolveWindowsAutoProxy(req *http.Request, cfg windowsProxyConfig) (*url.URL, error) {
	agent, _ := windows.UTF16PtrFromString("Curated")
	handle, _, err := openSession.Call(uintptr(unsafe.Pointer(agent)), 1, 0, 0, 0)
	if handle == 0 {
		return nil, fmt.Errorf("open system proxy resolver: %w", err)
	}
	defer closeSession.Call(handle)
	setTimeouts.Call(handle, 2000, 2000, 2000, 2000)
	options := autoProxyOptions{}
	if cfg.AutoConfigURL != nil {
		options.Flags = 2
		options.AutoConfigURL = cfg.AutoConfigURL
	} else {
		options.Flags = 1
		options.AutoDetectFlags = 3
	}
	// Keep credentials out of the resolver URL and do not auto-send account credentials.
	target := *req.URL
	target.User = nil
	raw, err := windows.UTF16PtrFromString(target.String())
	if err != nil {
		return nil, err
	}
	var info windowsProxyInfo
	ok, _, callErr := getProxyForURL.Call(handle, uintptr(unsafe.Pointer(raw)), uintptr(unsafe.Pointer(&options)), uintptr(unsafe.Pointer(&info)))
	defer freeWindowsString(info.Proxy)
	defer freeWindowsString(info.Bypass)
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
	if ok == 0 {
		return nil, callErr
	}
	if info.AccessType == 1 {
		return nil, nil
	}
	return proxyListURL(req.URL, windows.UTF16PtrToString(info.Proxy), windows.UTF16PtrToString(info.Bypass))
}
