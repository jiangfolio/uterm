// Package model 保存应用的数据与状态，以及不依赖页面的状态操作。
package model

import (
	"log"

	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"viva/internal/i18n"
	"viva/internal/settings"
)

// Model 保存窗口展示的全部状态。页面只读取并绑定字段；点击在页面声明处处理并改写状态。
type Model struct {
	Count    int
	Theme    ui.Theme
	Choice   i18n.Choice
	Language i18n.Language
	Messages i18n.Messages
}

// New 创建带浅色主题的初始状态，并恢复语言选项。
func New() *Model {
	m := &Model{Theme: ui.LightTheme(), Choice: i18n.ChoiceSystem}
	m.restoreLanguage()
	m.applyLanguage()
	return m
}

// LanguageChanged 在语言选项变化后刷新文案并保存选择。
func (m *Model) LanguageChanged() {
	m.applyLanguage()
	m.saveLanguage()
}

// ChoiceLabel 返回语言下拉某一项在当前界面语言下的名称。
func (m *Model) ChoiceLabel(choice i18n.Choice) string {
	switch choice {
	case i18n.ChoiceZhCN:
		return m.Messages.LanguageChinese
	case i18n.ChoiceZhTW:
		return m.Messages.LanguageZhTW
	case i18n.ChoiceEn:
		return m.Messages.LanguageEnglish
	default:
		return m.Messages.FollowSystem
	}
}

// restoreLanguage 读取上次保存的语言选项；没有存档时跟随系统。
func (m *Model) restoreLanguage() {
	// 1. 读取上次保存的语言选项；文件不存在视为首次启动
	// 2. 读出值并校验，读失败记日志后仍跟随系统
	raw, err := settings.LoadLanguage()
	if err != nil {
		log.Printf("read language choice: %v", err)
		m.Choice = i18n.ChoiceSystem
		return
	}
	m.Choice = i18n.ParseChoice(raw)
}

// saveLanguage 把当前语言选项写入配置目录。
func (m *Model) saveLanguage() {
	if err := settings.SaveLanguage(string(m.Choice)); err != nil {
		log.Printf("save language choice: %v", err)
	}
}

// applyLanguage 按当前选项刷新文案目录，并同步文字引擎语言。
func (m *Model) applyLanguage() {
	// 1. 按选项和系统语言列表得到实际界面语言
	// 2. 换成对应文案目录
	// 3. 告诉文字引擎当前语言，便于缺字回退
	m.Language = i18n.Resolve(m.Choice, vivaapp.PreferredLanguages())
	m.Messages = i18n.For(m.Language)
	vivaapp.SetTextLanguage(m.Language.String())
}
