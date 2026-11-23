package proxyenv

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

func macSystemProxy(target *url.URL, output string) (*url.URL, error) {
	settings := map[string]string{}
	var exceptions []string
	inExceptions := false
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "ExceptionsList :") {
			inExceptions = true
			continue
		}
		if line == "}" {
			inExceptions = false
			continue
		}
		key, value, ok := strings.Cut(line, " : ")
		if !ok {
			continue
		}
		if inExceptions {
			exceptions = append(exceptions, value)
		} else {
			settings[key] = value
		}
	}
	if settings["ExcludeSimpleHostnames"] == "1" {
		exceptions = append(exceptions, "<local>")
	}
	if localTarget(target) || bypassTarget(target, strings.Join(exceptions, ";")) {
		return nil, nil
	}
	if settings["ProxyAutoConfigEnable"] == "1" || settings["ProxyAutoDiscoveryEnable"] == "1" {
		return nil, fmt.Errorf("macOS automatic proxy scripts are not supported by Server; use a manual proxy")
	}
	protocol := strings.ToUpper(target.Scheme)
	if settings[protocol+"Enable"] == "1" {
		return parseSystemProxy(net.JoinHostPort(settings[protocol+"Proxy"], settings[protocol+"Port"]), "http")
	}
	if settings["SOCKSEnable"] == "1" {
		return parseSystemProxy(net.JoinHostPort(settings["SOCKSProxy"], settings["SOCKSPort"]), "socks5")
	}
	return nil, nil
}
