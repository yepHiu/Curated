// Package opencode manages private OpenCode services for Curated chat and organization sessions.
package opencode

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"curated-backend/internal/version"
)

//go:embed config.json
var configuration []byte

// binary resolves a Server-owned executable or an explicit developer override.
func binary() (string, error) {
	if path := os.Getenv("CURATED_OPENCODE_BIN"); version.Channel == "dev" && path != "" {
		if !filepath.IsAbs(path) {
			return "", errors.New("CURATED_OPENCODE_BIN must be absolute")
		}
		return path, nil
	}
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	name := "opencode"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bundled := filepath.Join(filepath.Dir(self), "third_party", "opencode", name)
	if version.Channel == "dev" {
		if _, err := os.Stat(bundled); os.IsNotExist(err) {
			// Resolve only the build checkout, never a directory supplied by a chat request.
			_, source, _, ok := runtime.Caller(0)
			if ok && filepath.IsAbs(source) {
				target := strings.NewReplacer("darwin", "macos", "amd64", "x64").Replace(runtime.GOOS + "-" + runtime.GOARCH)
				return filepath.Join(filepath.Dir(source), "..", "..", "..", ".workspace", "opencode", target, name), nil
			}
		}
	}
	return bundled, nil
}

// RunOrganization isolates each new input. A correction may continue the current
// item in the sequential job’s native session.
func (s *Session) RunOrganization(ctx context.Context, question, instructions string, correction bool, handler http.Handler) (string, error) {
	if !correction {
		s.id = ""
	} else if s.id == "" {
		return "", errors.New("missing organization session for correction")
	}
	return s.Run(ctx, question, instructions, handler, func(string) {})
}

// Run 为本轮创建独立授权的回环接口，在原生会话就绪后投递一次用户请求。
func (s *Session) Run(ctx context.Context, question, instructions string, handler http.Handler, progress func(string)) (string, error) {
	path, err := binary()
	if err != nil {
		return "", err
	}
	if _, err = os.Stat(path); err != nil {
		return "", errors.New("OpenCode 2.4.5 is missing from the Server installation")
	}
	if s.home == "" {
		s.home, err = os.MkdirTemp("", "curated-opencode-")
		if err != nil {
			return "", err
		}
	}
	home := s.home
	cfg := filepath.Join(home, "opencode.json")
	work := filepath.Join(home, "work")
	if err = os.MkdirAll(work, 0700); err != nil {
		return "", err
	}
	// 指令作为 OpenCode 原生工作区资源载入，不在模型代理里重写引擎提示。
	if s.process == nil || s.id == "" {
		if err = os.WriteFile(filepath.Join(work, "AGENTS.md"), []byte(instructions), 0600); err != nil {
			return "", err
		}
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	var secret [32]byte
	if _, err = rand.Read(secret[:]); err != nil {
		listener.Close()
		return "", err
	}
	token := hex.EncodeToString(secret[:])
	addr := listener.Addr().String()
	// Both endpoints exist only for this turn. Reject browser, rebinding and unauthenticated requests.
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ctx.Err() != nil || r.Host != addr || r.Header.Get("Origin") != "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			http.Error(w, "forbidden", 403)
			return
		}
		handler.ServeHTTP(w, r)
	})}

	// Close the listener before waiting for handlers so no new turn work can enter.
	defer func() {
		shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil {
			srv.Close()
		}
	}()
	go srv.Serve(listener)
	env := []string{"HOME=" + home, "USERPROFILE=" + home, "APPDATA=" + filepath.Join(home, "roaming"), "LOCALAPPDATA=" + filepath.Join(home, "local"), "OPENCODE_CONFIG=" + cfg}
	for _, name := range []string{"CONFIG", "DATA", "CACHE", "STATE"} {
		env = append(env, "XDG_"+name+"_HOME="+filepath.Join(home, name))
	}
	for _, name := range []string{"SystemRoot", "TMPDIR", "TEMP", "TMP", "PATH"} {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}
	// 每轮轮换两个私有端点。常驻服务重载字面值，旧令牌和旧监听器随上一轮失效。
	config := bytes.ReplaceAll(configuration, []byte("{env:CURATED_TURN_URL}"), []byte("http://"+addr))
	config = bytes.ReplaceAll(config, []byte("{env:CURATED_TURN_TOKEN}"), []byte(token))
	if err = os.WriteFile(cfg, config, 0600); err != nil {
		return "", err
	}
	if s.process != nil {
		resp, err := s.request(ctx, "POST", "/api/location/reload", nil)
		if err == nil {
			resp.Body.Close()
		} else if ctx.Err() != nil {
			return "", ctx.Err()
		} else {
			// 尚未投递用户消息，空闲服务退出时可从同一原生会话目录启动。
			s.stopService()
		}
	}
	if s.process == nil {
		if err = s.startService(ctx, path, env); err != nil {
			return "", err
		}
	}
	return s.prompt(ctx, question, progress)
}
