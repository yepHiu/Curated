// Package opencode runs the bundled CLI in a disposable directory for one chat turn.
package opencode

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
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

// Run starts a private authenticated loopback bridge and joins both server and process on exit.
func Run(ctx context.Context, question string, handler http.Handler) (string, error) {
	path, err := binary()
	if err != nil {
		return "", err
	}
	if _, err = os.Stat(path); err != nil {
		return "", errors.New("OpenCode 2.4.5 is missing from the Server installation")
	}
	home, err := os.MkdirTemp("", "curated-opencode-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(home)
	cfg := filepath.Join(home, "opencode.json")
	if err = os.WriteFile(cfg, configuration, 0600); err != nil {
		return "", err
	}
	work := filepath.Join(home, "work")
	if err = os.Mkdir(work, 0700); err != nil {
		return "", err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	var secret [32]byte
	rand.Read(secret[:])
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
	processCtx, stop := context.WithCancel(ctx)
	// Close the listener before waiting for handlers so no new turn work can enter.
	defer func() {
		stop()
		shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil {
			srv.Close()
		}
	}()
	go srv.Serve(listener)
	env := []string{"HOME=" + home, "USERPROFILE=" + home, "APPDATA=" + filepath.Join(home, "roaming"), "LOCALAPPDATA=" + filepath.Join(home, "local"), "OPENCODE_CONFIG=" + cfg, "CURATED_TURN_TOKEN=" + token, "CURATED_TURN_URL=http://" + addr}
	for _, name := range []string{"CONFIG", "DATA", "CACHE", "STATE"} {
		env = append(env, "XDG_"+name+"_HOME="+filepath.Join(home, name))
	}
	for _, name := range []string{"SystemRoot", "TMPDIR", "TEMP", "TMP", "PATH"} {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}
	cmd := exec.CommandContext(processCtx, path, "run", "--standalone", "--format", "json", "--title", "Curated")
	cmd.Stdin = strings.NewReader(question)
	cmd.Env = env
	cmd.Dir = work
	cmd.WaitDelay = 3 * time.Second
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err = cmd.Start(); err != nil {
		return "", errors.New("OpenCode could not start")
	}
	var answer strings.Builder
	finished := false
	scan := bufio.NewScanner(pipe)
	scan.Buffer(make([]byte, 8192), 4<<20)
	for scan.Scan() {
		var e struct {
			Type string
			Part struct{ Text, Reason string }
		}
		if json.Unmarshal(scan.Bytes(), &e) != nil || e.Type == "error" {
			stop()
			break
		}
		switch e.Type {
		case "step_start":
			answer.Reset()
			finished = false
		case "text":
			if answer.Len()+len(e.Part.Text) > 256<<10 {
				stop()
			} else {
				answer.WriteString(e.Part.Text)
			}
		case "step_finish":
			finished = e.Part.Reason == "stop"
		}
	}
	if scan.Err() != nil {
		stop()
	}
	if err = cmd.Wait(); err != nil || !finished || processCtx.Err() != nil {
		return "", errors.New("OpenCode did not finish the chat turn")
	}
	return answer.String(), nil
}
