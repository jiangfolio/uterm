// Package pages 声明应用窗口的页面。
package pages

import (
	"fmt"

	"github.com/vivaui/viva/ui"
	"viva/internal/components"
	"viva/internal/i18n"
	"viva/internal/model"
)

// Title 是窗口标题和页面标题显示的应用名。
const Title = "viva"

// Page 声明主页面内容。每次重绘都会根据 m 再跑一遍。
func Page(m *model.Model) {
	// 1. 读取主题和当前文案
	// 2. 声明自定义标题栏与底部分割线
	// 3. 下方铺满剩余区域，展示说明、计数、操作按钮和语言切换
	// 4. 在按钮和语言下拉声明处处理交互：改计数或切换语言
	theme := ui.PageTheme()
	msg := m.Messages
	ui.Column().Fill().Background(theme.Background).Children(func() {
		components.Titlebar(Title)
		ui.Divider().Height(1).FillWidth().Background(theme.Border)
		ui.Column().Grow(1).Pad(24).Gap(12).Children(func() {
			ui.Text(Title).FontSize(20).Bold()
			ui.Paragraph(msg.Hint, 3).Muted()
			ui.Spacer()
			ui.Text(fmt.Sprintf(msg.CountFmt, m.Count)).FontSize(28).Bold()
			ui.Row().Gap(8).Children(func() {
				if ui.Button(msg.AddOne).Clicked() {
					m.Count++
				}
				if ui.Button(msg.Reset).Outline().Clicked() {
					m.Count = 0
				}
			})
			ui.Row().Gap(8).Items(ui.Center).Children(func() {
				ui.Text(msg.Language).Muted()
				if ui.Select(&m.Choice, i18n.Choices, m.ChoiceLabel).Label(msg.Language).Width(180).Changed() {
					m.LanguageChanged()
				}
			})
		})
	})
}
