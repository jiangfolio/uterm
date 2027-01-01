package docker

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"uterm/internal/remote"
	"uterm/internal/session"
	"uterm/internal/terminal"

	"github.com/moby/moby/client"
	"golang.org/x/crypto/ssh"
)

const localHostID = "local"

type connPool struct {
	manager  *session.Manager
	terminal *terminal.Service
}

func isLocal(hostID string) bool {
	text := strings.TrimSpace(hostID)
	return text == "" || text == localHostID
}

// openClient 按主机打开 Docker Engine 客户端。
func (p *connPool) openClient(hostID string) (*client.Client, func(), error) {
	// 1. 本机走默认套接字
	// 2. 远端复用或新建已认证 SSH
	// 3. 优先转发 docker.sock，失败再试 dial-stdio
	if isLocal(hostID) {
		cli, err := client.New(client.FromEnv, client.WithAPIVersionNegotiation())
		if err != nil {
			return nil, nil, fmt.Errorf("无法连接本机 Docker")
		}
		return cli, func() { _ = cli.Close() }, nil
	}
	if !remote.ValidHostID(hostID) {
		return nil, nil, fmt.Errorf("主机无效")
	}
	sshClient, owned, err := p.sshClient(hostID)
	if err != nil {
		return nil, nil, err
	}
	cli, err := dockerOverSSH(sshClient)
	if err != nil {
		if owned {
			_ = sshClient.Close()
		}
		return nil, nil, err
	}
	closer := func() {
		_ = cli.Close()
		if owned {
			_ = sshClient.Close()
		}
	}
	return cli, closer, nil
}

func (p *connPool) sshClient(hostID string) (*ssh.Client, bool, error) {
	if p.manager != nil {
		if sess := p.manager.FindSSHByHost(hostID); sess != nil {
			if client, err := p.manager.Client(sess.ID); err == nil && client != nil {
				return client, false, nil
			}
		}
	}
	if p.terminal == nil {
		return nil, false, fmt.Errorf("无法建立 SSH 连接")
	}
	client, _, err := p.terminal.DialHost(hostID)
	if err != nil {
		return nil, false, err
	}
	return client, true, nil
}

func dockerOverSSH(sshClient *ssh.Client) (*client.Client, error) {
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		conn, err := sshClient.Dial("unix", "/var/run/docker.sock")
		if err == nil {
			return conn, nil
		}
		stdio, stdioErr := dialStdio(sshClient, false)
		if stdioErr == nil {
			return stdio, nil
		}
		sudoConn, sudoErr := dialStdio(sshClient, true)
		if sudoErr == nil {
			return sudoConn, nil
		}
		return nil, fmt.Errorf("无法连接远端 Docker")
	}
	httpClient := &http.Client{
		Transport: &http.Transport{
			DialContext:       dial,
			DisableKeepAlives: true,
		},
		Timeout: 30 * time.Second,
	}
	return client.New(
		client.WithHost("tcp://docker"),
		client.WithHTTPClient(httpClient),
		client.WithDialContext(dial),
		client.WithAPIVersionNegotiation(),
	)
}

type stdioConn struct {
	io.Reader
	io.WriteCloser
	sess *ssh.Session
}

func (c *stdioConn) Close() error {
	_ = c.WriteCloser.Close()
	if c.sess != nil {
		_ = c.sess.Close()
	}
	return nil
}

func (c *stdioConn) LocalAddr() net.Addr              { return dummyAddr("local") }
func (c *stdioConn) RemoteAddr() net.Addr             { return dummyAddr("remote") }
func (c *stdioConn) SetDeadline(time.Time) error      { return nil }
func (c *stdioConn) SetReadDeadline(time.Time) error  { return nil }
func (c *stdioConn) SetWriteDeadline(time.Time) error { return nil }

type dummyAddr string

func (a dummyAddr) Network() string { return "ssh" }
func (a dummyAddr) String() string  { return string(a) }

func dialStdio(sshClient *ssh.Client, sudo bool) (net.Conn, error) {
	sess, err := sshClient.NewSession()
	if err != nil {
		return nil, err
	}
	stdin, err := sess.StdinPipe()
	if err != nil {
		_ = sess.Close()
		return nil, err
	}
	stdout, err := sess.StdoutPipe()
	if err != nil {
		_ = sess.Close()
		return nil, err
	}
	cmd := "docker system dial-stdio"
	if sudo {
		cmd = "sudo -n docker system dial-stdio"
	}
	if err := sess.Start(cmd); err != nil {
		_ = sess.Close()
		return nil, err
	}
	return &stdioConn{Reader: stdout, WriteCloser: stdin, sess: sess}, nil
}
