// Package settings 负责应用本地设置的持久化读写。
package settings

import (
	"os"
	"path/filepath"
	"strings"
)

const languageFileName = "language"

// languageConfigPath 返回保存语言选项的文件路径。
func languageConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "viva", languageFileName), nil
}

// LoadLanguage 读取上次保存的语言选项；文件不存在时返回空字符串和 nil。
func LoadLanguage() (string, error) {
	// 1. 定位配置文件；路径拿不到直接返回错误
	// 2. 读取配置文本；不存在视为首次启动，其它读失败向上返回
	path, err := languageConfigPath()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

// SaveLanguage 把当前语言选项写入配置目录。
func SaveLanguage(choice string) error {
	// 1. 定位配置文件
	// 2. 确保配置文件所在目录存在
	// 3. 写入选项文本
	path, err := languageConfigPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(choice+"\n"), 0o644)
}
