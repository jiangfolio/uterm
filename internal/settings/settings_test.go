package settings

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSaveAndLoadLanguage 校验语言选项能写入配置目录并在之后读回。
func TestSaveAndLoadLanguage(t *testing.T) {
	// 1. 使用临时配置目录，确认首次读取得到空值
	// 2. 保存语言选项并读回
	// 3. 确认文件落在应用自己的配置目录下
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	got, err := LoadLanguage()
	if err != nil {
		t.Fatalf("load on first run: %v", err)
	}
	if got != "" {
		t.Fatalf("first run language = %q, want empty", got)
	}
	if err := SaveLanguage("zh-TW"); err != nil {
		t.Fatal(err)
	}
	got, err = LoadLanguage()
	if err != nil {
		t.Fatal(err)
	}
	if got != "zh-TW" {
		t.Fatalf("loaded language = %q, want zh-TW", got)
	}
	path := filepath.Join(dir, "viva", languageFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("saved language file: %v", err)
	}
	if string(data) != "zh-TW\n" {
		t.Fatalf("saved language file = %q", data)
	}
}
