package settings

import (
	"encoding/json"
	"fmt"
	"strings"

	"uterm/internal/store"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const settingsKey = "app_settings"

// Values 应用本地配置。
type Values struct {
	Theme            string `json:"theme"`
	Language         string `json:"language"`
	TerminalFontSize int    `json:"terminal_font_size"`
	TerminalFont     string `json:"terminal_font"`
	EditorFontSize   int    `json:"editor_font_size"`
	EditorFont       string `json:"editor_font"`
	EditorTheme      string `json:"editor_theme"`
	EditorWrap       bool   `json:"editor_wrap"`
	SFTPShowHidden   bool   `json:"sftp_show_hidden"`
	ConfirmClose     bool   `json:"confirm_close"`
}

// Service 设置读写服务。
type Service struct {
	store *store.Store
	app   *application.App
}

// NewService 创建设置服务。
func NewService(st *store.Store) *Service {
	return &Service{store: st}
}

// SetApp 注入应用实例，用于跨窗口广播。
//
//wails:ignore
func (s *Service) SetApp(app *application.App) {
	s.app = app
}

func defaultValues() Values {
	return Values{
		Theme:            "auto",
		Language:         "auto",
		TerminalFontSize: 13,
		TerminalFont:     "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace",
		EditorFontSize:   13,
		EditorFont:       "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace",
		EditorTheme:      "dark",
		EditorWrap:       false,
		SFTPShowHidden:   false,
		ConfirmClose:     true,
	}
}

// Get 读取配置，缺省项用默认值补齐。
func (s *Service) Get() (Values, error) {
	raw, err := s.store.GetSetting(settingsKey)
	if err != nil {
		return Values{}, err
	}
	values := defaultValues()
	if raw == "" {
		return values, nil
	}
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		return defaultValues(), nil
	}
	if values.Theme == "" {
		values.Theme = "auto"
	}
	if values.Language == "" {
		values.Language = "auto"
	}
	if values.TerminalFontSize <= 0 {
		values.TerminalFontSize = 13
	}
	if values.TerminalFont == "" {
		values.TerminalFont = defaultValues().TerminalFont
	}
	if values.EditorFontSize <= 0 {
		values.EditorFontSize = 13
	}
	if values.EditorFont == "" {
		values.EditorFont = defaultValues().EditorFont
	}
	if values.EditorTheme != "light" && values.EditorTheme != "dark" && values.EditorTheme != "auto" {
		values.EditorTheme = "dark"
	}
	return values, nil
}

// Save 保存配置并通知所有窗口。
func (s *Service) Save(values Values) (Values, error) {
	if values.Theme == "" {
		values.Theme = "auto"
	}
	if values.Language == "" {
		values.Language = "auto"
	}
	if values.TerminalFontSize < 10 {
		values.TerminalFontSize = 10
	}
	if values.TerminalFontSize > 28 {
		values.TerminalFontSize = 28
	}
	if values.EditorFontSize < 10 {
		values.EditorFontSize = 10
	}
	if values.EditorFontSize > 28 {
		values.EditorFontSize = 28
	}
	if values.EditorFont == "" {
		values.EditorFont = defaultValues().EditorFont
	}
	if values.EditorTheme != "light" && values.EditorTheme != "dark" && values.EditorTheme != "auto" {
		values.EditorTheme = "dark"
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return Values{}, err
	}
	if err := s.store.SetSetting(settingsKey, string(raw)); err != nil {
		return Values{}, err
	}
	if s.app != nil {
		s.app.Event.Emit("settings:changed", values)
	}
	return values, nil
}

// 界面偏好键及对应值长度上限，禁止前端写入其它配置。
var prefLimits = map[string]int{
	"uterm.update.skipped":          64,
	"uterm.agent.mode":              16,
	"uterm.agent.agent_mode":        16,
	"uterm.agent.chats":             8 << 20,
	"uterm.sftp.split":              32,
	"uterm.sftp.show_hidden":        8,
	"uterm.sftp.show_hidden_local":  8,
	"uterm.sftp.show_hidden_remote": 8,
	"uterm.sftp.cols":               128,
	"uterm.term.sftp.height":        16,
	"uterm.rail.agent.width":        16,
	"uterm.term.cmdbar":             8,
	"uterm.monitor.panels":          8 << 10,
}

// GetPref 读取一条界面偏好，不存在返回空字符串。
func (s *Service) GetPref(key string) (string, error) {
	// 1. 只允许白名单键，避免读到应用配置或 Agent 密钥
	// 2. 从 SQLite 配置表取值
	key = strings.TrimSpace(key)
	if _, ok := prefLimits[key]; !ok {
		return "", fmt.Errorf("不支持的偏好项")
	}
	return s.store.GetSetting(key)
}

// SetPref 把一条界面偏好写入 SQLite。
func (s *Service) SetPref(key, value string) error {
	// 1. 校验键在白名单内
	// 2. 限制值长度，防止超大内容撑爆配置表
	// 3. 按主键写入个人目录中的数据库
	key = strings.TrimSpace(key)
	limit, ok := prefLimits[key]
	if !ok {
		return fmt.Errorf("不支持的偏好项")
	}
	if len(value) > limit {
		return fmt.Errorf("偏好内容过长")
	}
	return s.store.SetSetting(key, value)
}

// ListPrefs 返回全部界面偏好，供启动时一次加载。
func (s *Service) ListPrefs() (map[string]string, error) {
	// 1. 读出配置表全部键值
	// 2. 只保留界面偏好白名单，其它配置不外泄
	all, err := s.store.ListSettings()
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for key := range prefLimits {
		if value, ok := all[key]; ok {
			out[key] = value
		}
	}
	return out, nil
}
