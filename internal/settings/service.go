package settings

import (
	"encoding/json"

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
