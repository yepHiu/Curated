package opencode

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// host belongs to one App. Leases cover active jobs and resumable chats.
type host struct {
	mu      sync.Mutex
	current *service
	leases  int
	closed  bool
}

func (h *host) acquire(ctx context.Context) (*service, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, errors.New("Server engine is closed")
	}
	if h.current != nil && !h.current.alive() {
		h.current.close()
		h.current = nil
		h.leases = 0
	}
	if h.current == nil {
		s, err := newService(ctx)
		if err != nil {
			return nil, err
		}
		h.current = s
	}
	h.leases++
	return h.current, nil
}

func (h *host) release(s *service) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.current != s {
		return
	}
	h.leases--
	if h.leases == 0 {
		s.close()
		h.current = nil
	}
}

func (h *host) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	if h.current != nil {
		h.current.close()
		h.current = nil
	}
}

type turnRoute struct {
	ctx       context.Context
	directory string
	handler   http.Handler
	inflight  sync.WaitGroup
}

type service struct {
	home, url, password string
	process             *exec.Cmd
	stdin               io.WriteCloser
	exited              chan struct{}
	proxy               *http.Server
	address, token      string
	mu                  sync.Mutex
	closed              bool
	discovery           map[string]http.Handler
	turns               map[string]*turnRoute
}

func newService(ctx context.Context) (*service, error) {
	path, err := binary()
	if err != nil {
		return nil, err
	}
	if _, err = os.Stat(path); err != nil {
		return nil, errors.New("OpenCode 2.4.5 is missing from the Server installation")
	}
	home, err := os.MkdirTemp("", "curated-opencode-")
	if err != nil {
		return nil, err
	}
	s := &service{home: home, discovery: make(map[string]http.Handler), turns: make(map[string]*turnRoute)}
	ok := false
	defer func() {
		if !ok {
			s.close()
		}
	}()
	if err = os.Mkdir(filepath.Join(home, "work"), 0700); err != nil {
		return nil, err
	}
	var secret [32]byte
	if _, err = rand.Read(secret[:]); err != nil {
		return nil, err
	}
	s.token = hex.EncodeToString(secret[:])
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s.address = listener.Addr().String()
	s.proxy = &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(s.callback)}
	go s.proxy.Serve(listener)
	env := []string{"HOME=" + home, "USERPROFILE=" + home, "APPDATA=" + filepath.Join(home, "roaming"), "LOCALAPPDATA=" + filepath.Join(home, "local")}
	for _, key := range []string{"CONFIG", "DATA", "CACHE", "STATE"} {
		env = append(env, "XDG_"+key+"_HOME="+filepath.Join(home, key))
	}
	for _, key := range []string{"SystemRoot", "TMPDIR", "TEMP", "TMP", "PATH"} {
		if val, found := os.LookupEnv(key); found {
			env = append(env, key+"="+val)
		}
	}
	if err = s.startService(ctx, path, env); err != nil {
		return nil, err
	}
	ok = true
	return s, nil
}

func (s *service) close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	if s.proxy != nil {
		_ = s.proxy.Close()
	}
	if s.process != nil {
		_ = s.stdin.Close()
		_ = s.process.Process.Kill()
		<-s.exited
	}
	_ = os.RemoveAll(s.home)
}

// Immutable location config prevents a change of instructions or available tools
// in one session from reloading another session's MCP connection.
func (s *service) workspace(instructions, catalog string, discovery http.Handler) (string, error) {
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(instructions+"\x00"+catalog)))
	dir := filepath.Join(s.home, key)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return "", errors.New("Server engine closed")
	}
	if _, exists := s.discovery[dir]; exists {
		return dir, nil
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte(instructions), 0600); err != nil {
		return "", err
	}
	data := bytes.ReplaceAll(configuration, []byte("{env:CURATED_TURN_URL}"), []byte("http://"+s.address+"/"+key))
	data = bytes.ReplaceAll(data, []byte("{env:CURATED_TURN_TOKEN}"), []byte(s.token))
	if err := os.WriteFile(filepath.Join(dir, "opencode.json"), data, 0600); err != nil {
		return "", err
	}
	s.discovery[dir] = discovery
	return dir, nil
}

func (s *service) bind(id, dir string, ctx context.Context, handler http.Handler) func() {
	rt := &turnRoute{ctx: ctx, directory: dir, handler: handler}
	s.mu.Lock()
	s.turns[id] = rt
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.turns, id)
		s.mu.Unlock()
		rt.inflight.Wait()
	}
}

func (s *service) callback(w http.ResponseWriter, r *http.Request) {
	if r.Host != s.address || r.Header.Get("Origin") != "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.token)) != 1 {
		http.Error(w, "forbidden", 403)
		return
	}
	key, route, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if len(key) != 64 || strings.ContainsAny(key, "./\\") {
		http.NotFound(w, r)
		return
	}
	dir := filepath.Join(s.home, key)
	id := r.Header.Get("X-Opencode-Session-Id")
	r.URL.Path = "/" + route
	switch route {
	case "tools":
		if r.Method != "POST" {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
		var rpc struct {
			Method string
			Params struct {
				Meta struct {
					SessionID string `json:"ai.opencode/sessionID"`
				} `json:"_meta"`
			}
		}
		if err != nil || json.Unmarshal(b, &rpc) != nil {
			http.Error(w, "invalid MCP request", 400)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(b))
		if rpc.Method != "tools/call" {
			s.mu.Lock()
			handler := s.discovery[dir]
			s.mu.Unlock()
			if handler == nil {
				http.NotFound(w, r)
				return
			}
			handler.ServeHTTP(w, r)
			return
		}
		id = rpc.Params.Meta.SessionID
	case "v1/chat/completions":
	default:
		http.NotFound(w, r)
		return
	}
	s.mu.Lock()
	rt := s.turns[id]
	if s.closed || rt == nil || rt.directory != dir || rt.ctx.Err() != nil {
		s.mu.Unlock()
		http.Error(w, "turn closed", 410)
		return
	}
	rt.inflight.Add(1)
	s.mu.Unlock()
	defer rt.inflight.Done()
	requestCtx, cancel := context.WithCancel(r.Context())
	detach := context.AfterFunc(rt.ctx, cancel)
	defer detach()
	defer cancel()
	rt.handler.ServeHTTP(w, r.WithContext(requestCtx))
}

func (s *service) control(method, path string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if resp, err := s.request(ctx, method, path, nil); err == nil {
		resp.Body.Close()
	}
}

func (s *service) interrupt(id string) {
	s.control("POST", "/api/session/"+url.PathEscape(id)+"/interrupt")
}

func (s *service) removeSession(id string) { s.control("DELETE", "/api/session/"+url.PathEscape(id)) }

func (s *service) alive() bool {
	select {
	case <-s.exited:
		return false
	default:
		return true
	}
}
