// Package i18n 管理界面语言选项、系统语言识别和文案目录。
package i18n

import "strings"

// Language 选择一份界面文案目录。
type Language uint8

const (
	English Language = iota
	Chinese
	TraditionalChinese
)

// Choice 是设置里保存的选项：跟随系统，或固定某一种语言。
type Choice string

const (
	ChoiceSystem Choice = "system"
	ChoiceZhCN   Choice = "zh-CN"
	ChoiceZhTW   Choice = "zh-TW"
	ChoiceEn     Choice = "en"
)

// Choices 是语言下拉的固定顺序。
var Choices = []Choice{ChoiceSystem, ChoiceZhCN, ChoiceZhTW, ChoiceEn}

// Messages 是窗口上所有可见文案。新增语言时只补一份目录，不改调用处。
type Messages struct {
	Hint            string
	CountFmt        string
	AddOne          string
	Reset           string
	Language        string
	FollowSystem    string
	Minimize        string
	Maximize        string
	Restore         string
	Close           string
	LanguageEnglish string
	LanguageChinese string
	LanguageZhTW    string
}

// String 返回写入配置和 SetTextLanguage 用的语言标签。
func (language Language) String() string {
	switch language {
	case Chinese:
		return "zh-CN"
	case TraditionalChinese:
		return "zh-TW"
	default:
		return "en"
	}
}

// For 返回指定语言的文案目录。
func For(language Language) Messages {
	switch language {
	case Chinese:
		return chineseMessages
	case TraditionalChinese:
		return traditionalMessages
	default:
		return englishMessages
	}
}

// ChineseVariant 根据语言标签判断简体还是繁体。文字系统优先于地区。
func ChineseVariant(tag string) Language {
	// 1. 去掉编码后缀并统一小写
	// 2. 先看 Hans / Hant，文字系统优先于地区
	// 3. 再看 TW / HK / MO，其余中文标签当作简体
	tag, _, _ = strings.Cut(strings.ToLower(tag), ".")
	for _, part := range strings.FieldsFunc(tag, func(r rune) bool { return r == '-' || r == '_' }) {
		switch part {
		case "hans":
			return Chinese
		case "hant":
			return TraditionalChinese
		}
	}
	for _, part := range strings.FieldsFunc(tag, func(r rune) bool { return r == '-' || r == '_' }) {
		switch part {
		case "tw", "hk", "mo":
			return TraditionalChinese
		}
	}
	return Chinese
}

// PreferredLanguage 按系统语言列表选出界面语言；都对不上时用英语。
func PreferredLanguage(tags []string) Language {
	// 1. 逐个看系统给出的语言标签
	// 2. 中文再区分简体和繁体
	// 3. 英语直接采用
	// 4. 都对不上时回落到英语
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		primary := tag
		if i := strings.IndexAny(tag, "-_.@"); i >= 0 {
			primary = tag[:i]
		}
		switch strings.ToLower(primary) {
		case "zh":
			return ChineseVariant(tag)
		case "en":
			return English
		}
	}
	return English
}

// ParseChoice 把保存值还原成选项；无法识别时当作跟随系统。
func ParseChoice(tag string) Choice {
	value := Choice(strings.TrimSpace(tag))
	switch value {
	case ChoiceZhCN, ChoiceZhTW, ChoiceEn, ChoiceSystem:
		return value
	default:
		return ChoiceSystem
	}
}

// Resolve 根据当前选项和系统语言得到实际界面语言。
func Resolve(choice Choice, tags []string) Language {
	switch choice {
	case ChoiceZhCN:
		return Chinese
	case ChoiceZhTW:
		return TraditionalChinese
	case ChoiceEn:
		return English
	default:
		return PreferredLanguage(tags)
	}
}

var englishMessages = Messages{
	Hint:            "Edit main.go and save: viva dev reloads the window and keeps this count.",
	CountFmt:        "Count: %d",
	AddOne:          "Add one",
	Reset:           "Reset",
	Language:        "Language",
	FollowSystem:    "Follow system",
	Minimize:        "Minimize",
	Maximize:        "Maximize",
	Restore:         "Restore",
	Close:           "Close",
	LanguageEnglish: "English",
	LanguageChinese: "简体中文",
	LanguageZhTW:    "繁體中文",
}

var chineseMessages = Messages{
	Hint:            "修改 main.go 后保存，viva dev 会热重载窗口并保留当前计数。",
	CountFmt:        "计数：%d",
	AddOne:          "加一",
	Reset:           "重置",
	Language:        "语言",
	FollowSystem:    "跟随系统",
	Minimize:        "最小化",
	Maximize:        "最大化",
	Restore:         "还原",
	Close:           "关闭",
	LanguageEnglish: "English",
	LanguageChinese: "简体中文",
	LanguageZhTW:    "繁體中文",
}

var traditionalMessages = Messages{
	Hint:            "修改 main.go 後儲存，viva dev 會熱重載視窗並保留目前計數。",
	CountFmt:        "計數：%d",
	AddOne:          "加一",
	Reset:           "重設",
	Language:        "語言",
	FollowSystem:    "跟隨系統",
	Minimize:        "最小化",
	Maximize:        "最大化",
	Restore:         "還原",
	Close:           "關閉",
	LanguageEnglish: "English",
	LanguageChinese: "简体中文",
	LanguageZhTW:    "繁體中文",
}
