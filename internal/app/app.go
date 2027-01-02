// Package app 负责窗口装配与启动。
package app

import (
	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
	"viva/internal/components"
	"viva/internal/model"
	"viva/internal/pages"
)

// Run 创建应用状态并启动主窗口事件循环。
func Run() error {
	m := model.New()
	return desktop.Run(config(m), pageConfig(m))
}

// windowControls 按当前主题和语言给 Viva 绘制的窗口按钮上色、命名。
func windowControls(m *model.Model) vivaapp.WindowControlsStyle {
	msg := m.Messages
	return vivaapp.WindowControlsStyle{
		Foreground: m.Theme.Foreground,
		Hover:      m.Theme.Accent,
		Pressed:    m.Theme.Secondary,
		Minimize:   msg.Minimize,
		Maximize:   msg.Maximize,
		Restore:    msg.Restore,
		CloseName:  msg.Close,
		Appearance: vivaapp.WindowControlsAppearanceDesktop,
	}
}

// windowClearColor 把主题背景转成窗口清屏色，避免系统露出的边角仍是框架默认色。
func windowClearColor(color ui.Color) vivaapp.Color {
	return vivaapp.Color{Red: float64(color.Red), Green: float64(color.Green), Blue: float64(color.Blue), Alpha: 1}
}

// config 返回主窗口配置：自定义标题栏，窗口按钮由 Viva 按主题绘制。
func config(m *model.Model) vivaapp.Config {
	return vivaapp.Config{
		Title:          pages.Title,
		Width:          420,
		Height:         340,
		WindowMode:     vivaapp.WindowCustomTitlebar,
		TitlebarHeight: components.TitlebarHeight,
		WindowControls: func() vivaapp.WindowControlsStyle { return windowControls(m) },
		ClearColor:     windowClearColor(m.Theme.Background),
	}
}

// pageConfig 返回页面配置：页面视图和当前主题。
func pageConfig(m *model.Model) ui.PageConfig {
	return ui.PageConfig{View: func() { pages.Page(m) }, Theme: &m.Theme}
}
