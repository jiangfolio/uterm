package terminal

import (
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// rememberHostOS 在独立 SSH 会话里探测远端系统，成功后写回主机并通知前端。
func (s *Service) rememberHostOS(hostID string, client *ssh.Client) {
	// 1. 连接或主机无效则直接返回
	// 2. 执行探测命令并解析系统标识
	// 3. 写库后广播主机变更，失败不影响已建立的终端
	if s == nil || hostID == "" || client == nil {
		return
	}
	osID := detectRemoteOS(client)
	if osID == "" {
		return
	}
	if err := s.store.SaveHostOS(hostID, osID); err != nil {
		// 探测失败不影响已打开的会话，下次连接会再试
		return
	}
	if s.app != nil {
		s.app.Event.Emit("hosts:changed", true)
	}
}

// detectRemoteOS 先按 Unix 方式探测，失败再尝试 Windows 版本命令。
func detectRemoteOS(client *ssh.Client) string {
	// 1. 读取 uname 与 os-release
	// 2. 解析发行版标识
	// 3. Unix 命令不可用时再探测 Windows
	unixOut := runSSHOutput(client, "uname -s; echo '---'; cat /etc/os-release 2>/dev/null || true")
	if id := parseOSInfo(unixOut); id != "" {
		return id
	}
	winOut := runSSHOutput(client, "cmd /c ver")
	if strings.Contains(strings.ToLower(winOut), "windows") {
		return "windows"
	}
	return ""
}

// runSSHOutput 在独立会话执行探测命令，超时则放弃，避免卡住终端会话。
func runSSHOutput(client *ssh.Client, command string) string {
	session, err := client.NewSession()
	if err != nil {
		return ""
	}
	defer session.Close()
	done := make(chan []byte, 1)
	go func() {
		out, _ := session.CombinedOutput(command)
		done <- out
	}()
	select {
	case out := <-done:
		return string(out)
	case <-time.After(4 * time.Second):
		_ = session.Close()
		return ""
	}
}

// parseOSInfo 从探测输出里识别系统标识，优先使用 os-release。
func parseOSInfo(raw string) string {
	text := strings.ToLower(raw)
	if text == "" {
		return ""
	}
	if id := osReleaseID(text); id != "" {
		return id
	}
	switch {
	case strings.Contains(text, "darwin"):
		return "macos"
	case strings.Contains(text, "freebsd"):
		return "freebsd"
	case strings.Contains(text, "openbsd"):
		return "openbsd"
	case strings.Contains(text, "netbsd"):
		return "netbsd"
	case strings.Contains(text, "linux"):
		return "linux"
	default:
		return ""
	}
}

func osReleaseID(text string) string {
	id := ""
	like := ""
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "id="):
			id = strings.Trim(strings.TrimPrefix(line, "id="), `"'`)
		case strings.HasPrefix(line, "id_like="):
			like = strings.Trim(strings.TrimPrefix(line, "id_like="), `"'`)
		}
	}
	for _, item := range []string{id, like} {
		if mapped := mapOSToken(item); mapped != "" {
			return mapped
		}
	}
	return ""
}

func mapOSToken(raw string) string {
	token := strings.ToLower(strings.TrimSpace(raw))
	if token == "" {
		return ""
	}
	aliases := map[string]string{
		"ubuntu":     "ubuntu",
		"debian":     "debian",
		"centos":     "centos",
		"rhel":       "rhel",
		"redhat":     "rhel",
		"fedora":     "fedora",
		"arch":       "arch",
		"archlinux":  "arch",
		"alpine":     "alpine",
		"opensuse":   "opensuse",
		"sles":       "opensuse",
		"rocky":      "rocky",
		"almalinux":  "alma",
		"alma":       "alma",
		"amzn":       "amazon",
		"amazon":     "amazon",
		"ol":         "oracle",
		"oracle":     "oracle",
		"linuxmint":  "mint",
		"mint":       "mint",
		"raspbian":   "debian",
		"kali":       "kali",
		"manjaro":    "arch",
		"pop":        "ubuntu",
		"elementary": "ubuntu",
		"windows":    "windows",
		"darwin":     "macos",
		"macos":      "macos",
		"freebsd":    "freebsd",
	}
	if mapped, ok := aliases[token]; ok {
		return mapped
	}
	for _, part := range strings.Fields(token) {
		if mapped, ok := aliases[part]; ok {
			return mapped
		}
	}
	return ""
}
