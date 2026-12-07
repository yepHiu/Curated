package opencode

import (
	"io"
	"os"
	"os/exec"
	"sync"
	"time"
)

// Session 保存一个聊天独占的引擎目录，以及可从已发布记录恢复的上下文边界。
type Session struct {
	home, id      string
	url, password string
	process       *exec.Cmd
	stdin         io.WriteCloser
	Bootstrap     int
	Completed     int
	ResumeOK      bool
	checkpoint    [32]byte
	timer         *time.Timer
}

// stopService 结束当前私有服务并等待进程退出，再释放或重用其目录。
func (s *Session) stopService() {
	if s.process != nil {
		s.stdin.Close()
		_ = s.process.Process.Kill()
		_ = s.process.Wait()
		s.process = nil
	}
}

// Discard 关闭服务并移除其临时目录和未发布的引擎历史。
func (s *Session) Discard() {
	s.stopService()
	if s.home != "" {
		_ = os.RemoveAll(s.home)
		s.home = ""
	}
}

// Sessions 仅缓存最近使用的空闲聊天；正在执行的聊天各自持有独立的 Session。
type Sessions struct {
	mu     sync.Mutex
	idle   map[string]*Session
	closed bool
}

// Take 仅恢复模型、隐私设置和已发布历史都匹配的会话，避免引擎看到陈旧的草稿。
func (c *Sessions) Take(id string, checkpoint [32]byte) *Session {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.idle[id]
	delete(c.idle, id)
	if s != nil {
		s.timer.Stop()
		if s.checkpoint == checkpoint {
			s.ResumeOK = false
			return s
		}
		s.Discard()
	}
	return &Session{}
}

// Keep 只在发布与落库均完成后调用。闲置过期或缓存已满时释放临时目录。
func (c *Sessions) Keep(id string, s *Session, checkpoint [32]byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || !s.ResumeOK {
		s.Discard()
		return
	}
	if c.idle == nil {
		c.idle = make(map[string]*Session)
	}
	if len(c.idle) >= 4 {
		for key, old := range c.idle {
			old.timer.Stop()
			old.Discard()
			delete(c.idle, key)
			break
		}
	}
	s.checkpoint = checkpoint
	c.idle[id] = s
	s.timer = time.AfterFunc(5*time.Minute, func() {
		// 到期回调只能移除原租约，不能删除随后恢复或替换的会话。
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.idle[id] == s && s.checkpoint == checkpoint {
			delete(c.idle, id)
			s.Discard()
		}
	})
}

// Forget 在删除聊天时同步释放空闲的原生会话。
func (c *Sessions) Forget(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s := c.idle[id]; s != nil {
		s.timer.Stop()
		delete(c.idle, id)
		s.Discard()
	}
}

// Close 阻止正在收尾的请求再缓存会话，并清理全部闲置目录。
func (c *Sessions) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	for id, s := range c.idle {
		s.timer.Stop()
		delete(c.idle, id)
		s.Discard()
	}
}
