package paths

import (
	"os"
	"path/filepath"
	"runtime"
)

// DataDir 返回应用本地数据目录，并确保目录存在。
func DataDir() (string, error) {
	// 1. 按系统选择配置根目录
	// 2. 拼上 uterm 子目录
	// 3. 创建目录并返回绝对路径
	var root string
	switch runtime.GOOS {
	case "windows":
		root = os.Getenv("AppData")
		if root == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			root = filepath.Join(home, "AppData", "Roaming")
		}
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		root = filepath.Join(home, "Library", "Application Support")
	default:
		root = os.Getenv("XDG_CONFIG_HOME")
		if root == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			root = filepath.Join(home, ".config")
		}
	}
	dir := filepath.Join(root, "uterm")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// HomeDir 返回当前用户主目录。
func HomeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return home
}

// ShareDir 返回应用在个人目录下的共享数据根路径，用于读取旧的 WebView 本地存储。
func ShareDir() (string, error) {
	// 1. 按系统选择用户数据根目录
	// 2. 拼上 uterm 子目录
	var root string
	switch runtime.GOOS {
	case "windows":
		root = os.Getenv("LocalAppData")
		if root == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			root = filepath.Join(home, "AppData", "Local")
		}
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		root = filepath.Join(home, "Library", "Application Support")
	default:
		root = os.Getenv("XDG_DATA_HOME")
		if root == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			root = filepath.Join(home, ".local", "share")
		}
	}
	return filepath.Join(root, "uterm"), nil
}
