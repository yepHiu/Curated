package opencode

import (
	"sync"
	"time"
)

// Session owns one native conversation and its published history boundary.
type Session struct {
	host        *host
	service     *service
	id, toolset string
	Bootstrap   int
	Completed   int
	ResumeOK    bool
	checkpoint  [32]byte
	timer       *time.Timer
}

func (s *Session) forgetNative() {
	if s.id != "" {
		s.service.removeSession(s.id)
		s.id = ""
	}
}

// Discard drops this lease. The last lease also releases the Server process.
func (s *Session) Discard() {
	s.forgetNative()
	if s.service != nil {
		s.host.release(s.service)
	}
	*s = Session{host: s.host}
}

// A different native tool catalog needs a fresh location and published history.
func (s *Session) SelectToolset(key string) {
	if s.Completed > 0 && s.toolset != key {
		s.Discard()
	}
	s.toolset = key
}

// Sessions 仅缓存最近使用的空闲聊天；正在执行的聊天各自持有独立的 Session。
type Sessions struct {
	host   host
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
		if s.checkpoint == checkpoint && s.service.alive() {
			s.ResumeOK = false
			return s
		}
		s.Discard()
	}
	return c.New()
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
	if old := c.idle[id]; old != nil {
		old.timer.Stop()
		old.Discard()
		delete(c.idle, id)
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
	c.host.close()
	for id, s := range c.idle {
		s.timer.Stop()
		delete(c.idle, id)
		s.Discard()
	}
}

func (c *Sessions) New() *Session { return &Session{host: &c.host} }
