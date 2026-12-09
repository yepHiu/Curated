package opencode

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// serviceClient 只连接引擎的本机地址，拒绝重定向，避免将本机凭据发送到其他地址。
var serviceClient = &http.Client{Transport: &http.Transport{DisableKeepAlives: true, ResponseHeaderTimeout: 15 * time.Second}, CheckRedirect: func(*http.Request, []*http.Request) error {
	// 受管 API 不重定向。
	return http.ErrUseLastResponse
}}

// startService 启动 Server 的共享服务，并通过 stdout 握手获得临时端口。
func (s *service) startService(ctx context.Context, path string, env []string) error {
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return err
	}
	s.password = hex.EncodeToString(secret[:])
	cmd := exec.Command(path, "serve", "--stdio", "--hostname", "127.0.0.1", "--port", "0")
	cmd.Dir = filepath.Join(s.home, "work")
	cmd.Env = append(env, "OPENCODE_PASSWORD="+s.password, "OPENCODE_DISABLE_MODELS_FETCH=1")
	cmd.WaitDelay = time.Second
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		stdin.Close()
		return err
	}
	if err = cmd.Start(); err != nil {
		stdin.Close()
		return errors.New("OpenCode could not start")
	}
	s.exited = make(chan struct{})
	go func() { _ = cmd.Wait(); close(s.exited) }()
	s.process = cmd
	s.stdin = stdin
	ready := make(chan string, 1)
	go func() {
		// 只读取有界的首行地址，继续排空引擎日志但不向用户转发。
		reader := bufio.NewReader(stdout)
		line, err := reader.ReadSlice('\n')
		var greeting struct{ URL string }
		if err == nil {
			_ = json.Unmarshal(line, &greeting)
		}
		ready <- greeting.URL
		_, _ = io.Copy(io.Discard, reader)
	}()
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return errors.New("OpenCode startup timed out")
	case addr := <-ready:
		u, err := url.Parse(addr)
		if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.User != nil {
			return errors.New("OpenCode returned an invalid local endpoint")
		}
		s.url = "http://" + u.Host
	}
	return nil
}

// request 调用固定的本机 v2 API；返回体由调用者关闭，错误中不包含会话或凭据。
func (s *service) request(ctx context.Context, method, route string, body any) (*http.Response, error) {
	var payload []byte
	var err error
	if body != nil {
		payload, err = json.Marshal(body)
		if err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, s.url+route, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth("opencode", s.password)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := serviceClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		resp.Body.Close()
		return nil, fmt.Errorf("OpenCode service returned HTTP %d", resp.StatusCode)
	}
	return resp, nil
}

// prompt 先订阅事件再投递消息；只有本轮最终步骤正常停止并结束执行才发布正文。
func (s *service) prompt(ctx context.Context, id, question string, progress func(string)) (string, error) {
	// 引擎失去事件或中止在投递阶段时也能回收当前租约。
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	watchdog := time.AfterFunc(3*time.Minute, cancel)
	defer watchdog.Stop()

	events, err := s.request(ctx, "GET", "/api/event", nil)
	if err != nil {
		return "", err
	}
	defer events.Body.Close()
	route := "/api/session/" + url.PathEscape(id) + "/prompt"
	resp, err := s.request(ctx, "POST", route, map[string]string{"text": question})
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	var answer strings.Builder
	finished := false
	scan := bufio.NewScanner(events.Body)
	scan.Buffer(make([]byte, 8192), 4<<20)
	for scan.Scan() {
		line, ok := strings.CutPrefix(scan.Text(), "data:")
		if !ok {
			continue
		}
		var e struct {
			Type string
			Data struct{ SessionID, Text, Finish string }
		}
		if json.Unmarshal([]byte(line), &e) != nil || e.Data.SessionID != id {
			continue
		}
		watchdog.Reset(3 * time.Minute)
		switch e.Type {
		case "session.step.started":
			answer.Reset()
			finished = false
		case "session.step.first-token":
			progress("generating")
		case "session.retry.scheduled":
			progress("retrying")
		case "session.text.ended":
			if answer.Len()+len(e.Data.Text) > 256<<10 {
				return "", errors.New("OpenCode answer too large")
			}
			answer.WriteString(e.Data.Text)
		case "session.step.ended":
			finished = e.Data.Finish == "stop"
		case "session.execution.succeeded":
			if finished {
				return answer.String(), nil
			}
			return "", errors.New("OpenCode did not finish the chat turn")
		case "session.execution.interrupted", "session.execution.failed", "permission.asked", "form.created":
			return "", fmt.Errorf("OpenCode could not complete the chat turn (%s, auth=%t, connect=%t, unavailable=%t)", e.Type, strings.Contains(line, "401") || strings.Contains(line, "403"), strings.Contains(line, "connect"), strings.Contains(line, "available"))
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return "", errors.New("OpenCode event stream disconnected")
}

func (s *service) createSession(ctx context.Context, directory string) (string, error) {
	resp, err := s.request(ctx, "POST", "/api/session", map[string]any{"title": "Curated", "agent": "curated", "location": map[string]string{"directory": directory}})
	if err != nil {
		return "", err
	}
	var result struct{ Data struct{ ID string } }
	err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result)
	resp.Body.Close()
	if err != nil || !strings.HasPrefix(result.Data.ID, "ses_") {
		return "", errors.New("OpenCode did not create a session")
	}
	return result.Data.ID, nil
}
