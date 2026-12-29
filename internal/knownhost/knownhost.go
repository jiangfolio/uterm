package knownhost

import (
	"fmt"
	"net"

	"uterm/internal/ids"
	"uterm/internal/session"
	"uterm/internal/store"

	"golang.org/x/crypto/ssh"
)

// Store 读取和保存已信任主机指纹。
type Store interface {
	GetKnownHost(address string, port int) (*store.KnownHost, error)
	SaveKnownHost(address string, port int, fingerprint, keyType string) error
}

// Prompter 把未知指纹交给界面确认。
type Prompter interface {
	WaitHostKey(prompt session.HostKeyPrompt) bool
}

// Callback 校验远端主机指纹；未知或变更时等待用户确认后再落库。
func Callback(st Store, prompt Prompter, item store.Host) ssh.HostKeyCallback {
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		// 1. 计算当前指纹并读取本地已信任记录
		// 2. 指纹一致则直接放行
		// 3. 未知或变更时等待确认，接受后写入库
		fingerprint := ssh.FingerprintSHA256(key)
		known, err := st.GetKnownHost(item.Address, item.Port)
		if err != nil {
			return err
		}
		if known != nil && known.Fingerprint == fingerprint {
			return nil
		}
		req := session.HostKeyPrompt{
			PromptID:    ids.New(),
			HostID:      item.ID,
			Address:     item.Address,
			Port:        item.Port,
			Fingerprint: fingerprint,
			KeyType:     key.Type(),
			Mismatch:    known != nil,
		}
		if prompt == nil || !prompt.WaitHostKey(req) {
			return fmt.Errorf("已拒绝主机指纹")
		}
		return st.SaveKnownHost(item.Address, item.Port, fingerprint, key.Type())
	}
}
