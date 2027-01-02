package app

import (
	"fmt"
	"strings"
	"testing"

	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
	"viva/internal/i18n"
	"viva/internal/model"
	"viva/internal/settings"
)

// englishModel 创建固定英语界面的应用状态，避免受本机语言和已保存选项影响。
func englishModel(t *testing.T) *model.Model {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := settings.SaveLanguage(string(i18n.ChoiceEn)); err != nil {
		t.Fatal(err)
	}
	return model.New()
}

// open 在无窗口环境下驱动页面：使用真实绘制、输入和焦点规则。
func open(t *testing.T, m *model.Model) *vivaapp.Driver {
	t.Helper()
	page := ui.NewPage(pageConfig(m))
	driver, err := vivaapp.NewDriver(desktop.Configure(page, config(m)), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	return driver
}

// click 按控件可访问名称点击其中心，模拟用户操作。
func click(t *testing.T, driver *vivaapp.Driver, name string) {
	t.Helper()
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == name && !hit.IsLabel {
			b := hit.Bounds
			if err := driver.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatalf("no control named %q on screen", name)
}

// shows 判断当前画面是否包含指定文案。
func shows(driver *vivaapp.Driver, want string) bool {
	for _, label := range driver.Snapshot().Labels {
		if strings.Contains(label.Value, want) {
			return true
		}
	}
	return false
}

// TestButtonsChangeTheCount 校验累加与重置按钮会改写窗口计数。
func TestButtonsChangeTheCount(t *testing.T) {
	// 1. 无窗口打开页面，确认初始计数为 0
	// 2. 连续点击 Add one，画面计数应同步增加
	// 3. 点击 Reset 后计数回到 0
	m := englishModel(t)
	driver := open(t, m)
	if !shows(driver, "Count: 0") {
		t.Fatal("the window should start at zero")
	}
	for want := 1; want <= 3; want++ {
		click(t, driver, "Add one")
		if !shows(driver, fmt.Sprintf("Count: %d", want)) {
			t.Fatalf("after %d clicks the window does not show the count", want)
		}
	}
	click(t, driver, "Reset")
	if !shows(driver, "Count: 0") {
		t.Fatal("Reset did not zero the count")
	}
}

// TestLanguageSwitchUpdatesCopy 校验切换语言后按钮和计数文案一起更换。
func TestLanguageSwitchUpdatesCopy(t *testing.T) {
	// 1. 以英语打开窗口
	// 2. 切到简体中文后，按钮和计数改用中文
	// 3. 中文按钮仍能改写计数
	m := englishModel(t)
	driver := open(t, m)
	if !shows(driver, "Add one") {
		t.Fatal("the English window should show Add one")
	}
	click(t, driver, "Language")
	click(t, driver, "简体中文")
	if !shows(driver, "加一") || !shows(driver, "计数：0") {
		t.Fatal("the Chinese window should show the Chinese labels")
	}
	click(t, driver, "加一")
	if !shows(driver, "计数：1") {
		t.Fatal("the Chinese add button did not change the count")
	}
}

// TestLanguageSelectChangesCopy 校验下拉切换语言后画面文案立即换成新语言并保存。
func TestLanguageSelectChangesCopy(t *testing.T) {
	// 1. 用临时配置目录，避免改到本机已保存的语言
	// 2. 打开英语窗口，点开语言下拉并选简体中文
	// 3. 确认画面文案换成中文，并把选项写进配置
	m := englishModel(t)
	driver := open(t, m)
	click(t, driver, "Language")
	click(t, driver, "简体中文")
	if !shows(driver, "加一") || !shows(driver, "计数：0") {
		t.Fatal("choosing 简体中文 should switch the window copy")
	}
	saved, err := settings.LoadLanguage()
	if err != nil {
		t.Fatalf("saved language: %v", err)
	}
	if saved != string(i18n.ChoiceZhCN) {
		t.Fatalf("saved language = %q, want %q", saved, i18n.ChoiceZhCN)
	}
}

// TestRestoreLanguageReadsSavedChoice 校验重启后能读回上次保存的语言选项。
func TestRestoreLanguageReadsSavedChoice(t *testing.T) {
	// 1. 把繁体中文选项写入临时配置目录
	// 2. 新建应用状态并打开窗口
	// 3. 确认界面语言和文案与保存值一致
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := settings.SaveLanguage(string(i18n.ChoiceZhTW)); err != nil {
		t.Fatal(err)
	}
	m := model.New()
	driver := open(t, m)
	if !shows(driver, "計數：0") || !shows(driver, "重設") {
		t.Fatal("the restored window should show Traditional Chinese copy")
	}
}
