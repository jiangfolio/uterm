package host

import (
	"fmt"
	"strings"

	"uterm/internal/crypto"
	"uterm/internal/store"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// SecretPayload 编辑主机时回填的凭据，仅本机编辑窗口使用。
type SecretPayload struct {
	Password   string `json:"password"`
	Passphrase string `json:"passphrase"`
}

// SaveRequest 主机保存入参。密码字段仅写入时使用，列表接口不会回传。
type SaveRequest struct {
	ID             string `json:"id"`
	GroupID        string `json:"group_id"`
	Name           string `json:"name"`
	Address        string `json:"address"`
	Port           int    `json:"port"`
	Username       string `json:"username"`
	AuthType       string `json:"auth_type"`
	PrivateKeyPath string `json:"private_key_path"`
	Remark         string `json:"remark"`
	Password       string `json:"password"`
	Passphrase     string `json:"passphrase"`
	KeepPassword   bool   `json:"keep_password"`
	KeepPassphrase bool   `json:"keep_passphrase"`
}

// Service 主机与分组管理。
type Service struct {
	store *store.Store
	vault *crypto.Vault
	app   *application.App
}

// NewService 创建主机服务。
func NewService(st *store.Store, vault *crypto.Vault) *Service {
	return &Service{store: st, vault: vault}
}

// SecretFunc 返回仅供后端会话层使用的凭据解密函数。
func SecretFunc(s *Service) func(string) (string, string, error) {
	return s.decryptSecret
}

// SetApp 注入应用实例，不暴露给前端。
//
//wails:ignore
func (s *Service) SetApp(app *application.App) {
	s.app = app
}

func (s *Service) emitChanged() {
	if s.app != nil {
		s.app.Event.Emit("hosts:changed", true)
	}
}

// ListGroups 返回分组列表。
func (s *Service) ListGroups() ([]store.HostGroup, error) {
	return s.store.ListGroups()
}

// CreateGroup 新建分组。
func (s *Service) CreateGroup(name string) (store.HostGroup, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return store.HostGroup{}, fmt.Errorf("分组名称不能为空")
	}
	item, err := s.store.CreateGroup(name)
	if err == nil {
		s.emitChanged()
	}
	return item, err
}

// UpdateGroup 重命名分组。
func (s *Service) UpdateGroup(id, name string) error {
	name = strings.TrimSpace(name)
	if id == "" || name == "" {
		return fmt.Errorf("分组参数无效")
	}
	if err := s.store.UpdateGroup(id, name); err != nil {
		return err
	}
	s.emitChanged()
	return nil
}

// DeleteGroup 删除分组。
func (s *Service) DeleteGroup(id string) error {
	if id == "" {
		return fmt.Errorf("分组不存在")
	}
	if err := s.store.DeleteGroup(id); err != nil {
		return err
	}
	s.emitChanged()
	return nil
}

// ListHosts 按关键字搜索主机。
func (s *Service) ListHosts(keyword string) ([]store.Host, error) {
	return s.store.ListHosts(strings.TrimSpace(keyword))
}

// GetHost 读取单台主机。
func (s *Service) GetHost(id string) (store.Host, error) {
	if id == "" {
		return store.Host{}, fmt.Errorf("主机不存在")
	}
	return s.store.GetHost(id)
}

// GetHostSecret 解密已保存凭据，供编辑窗口回填。
func (s *Service) GetHostSecret(id string) (SecretPayload, error) {
	// 1. 确认主机存在
	// 2. 解密密码和私钥口令
	// 3. 仅返回给本机编辑界面，不写日志
	if id == "" {
		return SecretPayload{}, fmt.Errorf("主机不存在")
	}
	if _, err := s.store.GetHost(id); err != nil {
		return SecretPayload{}, err
	}
	password, passphrase, err := s.decryptSecret(id)
	if err != nil {
		return SecretPayload{}, fmt.Errorf("无法读取主机凭据")
	}
	return SecretPayload{Password: password, Passphrase: passphrase}, nil
}

// SaveHost 创建或更新主机，密码加密后落盘。
func (s *Service) SaveHost(req SaveRequest) (store.Host, error) {
	// 1. 规范化字段；名称为空时回落到地址
	// 2. 未改密时保留原密文
	// 3. 写入数据库并广播变更
	req.Name = strings.TrimSpace(req.Name)
	req.Address = strings.TrimSpace(req.Address)
	req.Username = strings.TrimSpace(req.Username)
	if req.Name == "" {
		req.Name = req.Address
	}
	item := store.Host{
		ID:             req.ID,
		GroupID:        req.GroupID,
		Name:           req.Name,
		Address:        req.Address,
		Port:           req.Port,
		Username:       req.Username,
		AuthType:       req.AuthType,
		PrivateKeyPath: strings.TrimSpace(req.PrivateKeyPath),
		Remark:         req.Remark,
	}

	var passwordCipher *string
	var passphraseCipher *string
	if req.Password != "" {
		cipherText, err := s.vault.Encrypt(req.Password)
		if err != nil {
			return store.Host{}, err
		}
		passwordCipher = &cipherText
	} else if req.ID != "" && !req.KeepPassword {
		empty := ""
		passwordCipher = &empty
	}
	if req.Passphrase != "" {
		cipherText, err := s.vault.Encrypt(req.Passphrase)
		if err != nil {
			return store.Host{}, err
		}
		passphraseCipher = &cipherText
	} else if req.ID != "" && !req.KeepPassphrase {
		empty := ""
		passphraseCipher = &empty
	}

	saved, err := s.store.SaveHost(item, passwordCipher, passphraseCipher)
	if err != nil {
		return store.Host{}, err
	}
	s.emitChanged()
	return saved, nil
}

// DeleteHost 删除主机。
func (s *Service) DeleteHost(id string) error {
	if id == "" {
		return fmt.Errorf("主机不存在")
	}
	if err := s.store.DeleteHost(id); err != nil {
		return err
	}
	s.emitChanged()
	return nil
}

// ImportSSHConfig 从 ssh config 导入主机，已存在同名同地址的记录跳过。
func (s *Service) ImportSSHConfig() (int, error) {
	// 1. 解析默认 ssh config
	// 2. 与现有主机按名称+地址去重
	// 3. 写入新主机并返回导入数量
	blocks, err := parseSSHConfig(defaultSSHConfigPath())
	if err != nil {
		return 0, fmt.Errorf("无法读取 ~/.ssh/config")
	}
	existing, err := s.store.ListHosts("")
	if err != nil {
		return 0, err
	}
	seen := map[string]struct{}{}
	for _, item := range existing {
		seen[item.Name+"|"+item.Address] = struct{}{}
	}
	count := 0
	for _, block := range blocks {
		item := blockToHost(block)
		key := item.Name + "|" + item.Address
		if _, ok := seen[key]; ok {
			continue
		}
		if _, err := s.store.SaveHost(item, nil, nil); err != nil {
			return count, err
		}
		seen[key] = struct{}{}
		count++
	}
	if count > 0 {
		s.emitChanged()
	}
	return count, nil
}

// decryptSecret 解密主机凭据，仅供会话层连接时使用。
func (s *Service) decryptSecret(hostID string) (password, passphrase string, err error) {
	secret, err := s.store.GetSecret(hostID)
	if err != nil {
		return "", "", err
	}
	password, err = s.vault.Decrypt(secret.PasswordCipher)
	if err != nil {
		return "", "", err
	}
	passphrase, err = s.vault.Decrypt(secret.PassphraseCipher)
	return password, passphrase, err
}
