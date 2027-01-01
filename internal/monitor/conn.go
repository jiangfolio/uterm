package monitor

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"uterm/internal/remote"
	"uterm/internal/session"
	"uterm/internal/terminal"

	"golang.org/x/crypto/ssh"
)

type connPool struct {
	mu       sync.Mutex
	owned    map[string]*ssh.Client
	manager  *session.Manager
	terminal *terminal.Service
}

func newConnPool(manager *session.Manager, term *terminal.Service) *connPool {
	return &connPool{owned: map[string]*ssh.Client{}, manager: manager, terminal: term}
}

// Client 返回已认证 SSH 客户端。优先复用终端连接，否则由监控服务自建并持有。
func (p *connPool) Client(hostID string) (*ssh.Client, error) {
	// 1. 校验主机 ID
	// 2. 已有交互会话则复用，关掉标签不影响监控自建连接
	// 3. 没有现成连接时独立拨号并缓存
	if !remote.ValidHostID(hostID) {
		return nil, fmt.Errorf("主机无效")
	}
	if p.manager != nil {
		if sess := p.manager.FindSSHByHost(hostID); sess != nil {
			if client, err := p.manager.Client(sess.ID); err == nil && client != nil {
				return client, nil
			}
		}
	}
	p.mu.Lock()
	if client := p.owned[hostID]; client != nil {
		p.mu.Unlock()
		return client, nil
	}
	p.mu.Unlock()
	if p.terminal == nil {
		return nil, fmt.Errorf("无法建立 SSH 连接")
	}
	client, _, err := p.terminal.DialHost(hostID)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	if existing := p.owned[hostID]; existing != nil {
		p.mu.Unlock()
		_ = client.Close()
		return existing, nil
	}
	p.owned[hostID] = client
	p.mu.Unlock()
	return client, nil
}

// Drop 丢掉监控自建的失效连接，下次重新认证拨号。
func (p *connPool) Drop(hostID string) {
	p.mu.Lock()
	client := p.owned[hostID]
	delete(p.owned, hostID)
	p.mu.Unlock()
	if client != nil {
		_ = client.Close()
	}
}

// Close 关闭监控服务自己持有的 SSH，不停止远端 Agent。
func (p *connPool) Close() {
	p.mu.Lock()
	clients := p.owned
	p.owned = map[string]*ssh.Client{}
	p.mu.Unlock()
	for _, client := range clients {
		if client != nil {
			_ = client.Close()
		}
	}
}

func isLocal(hostID string) bool {
	text := strings.TrimSpace(hostID)
	return text == "" || text == localHostID
}

func runRemote(client *ssh.Client, command string, timeout time.Duration) (string, error) {
	return remote.RunSSH(client, command, timeout)
}
