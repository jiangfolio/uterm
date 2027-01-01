package settings

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"unicode/utf16"

	"uterm/internal/paths"
	"uterm/internal/store"

	_ "github.com/glebarez/go-sqlite"
)

// MigrateLegacyPrefs 把旧 WebView 本地偏好迁入个人目录中的 SQLite。
func MigrateLegacyPrefs(st *store.Store) error {
	// 1. 存储未就绪则直接返回
	// 2. 扫描个人目录下旧的 WebView localStorage
	// 3. 仅在库中缺失或对话记录是空壳时写入白名单键
	if st == nil {
		return nil
	}
	shareDir, err := paths.ShareDir()
	if err != nil {
		return err
	}
	legacy, err := readLegacyPrefs(filepath.Join(shareDir, "storage"))
	if err != nil {
		return err
	}
	for key, value := range legacy {
		if _, ok := prefLimits[key]; !ok || value == "" {
			continue
		}
		current, err := st.GetSetting(key)
		if err != nil {
			return err
		}
		if current != "" && !(key == "uterm.agent.chats" && !chatHasHistory(current) && chatHasHistory(value)) {
			continue
		}
		if err := st.SetSetting(key, value); err != nil {
			return err
		}
	}
	return nil
}

// readLegacyPrefs 读取所有旧 localStorage 库，同一键保留更完整的一份。
func readLegacyPrefs(storageRoot string) (map[string]string, error) {
	out := map[string]string{}
	if storageRoot == "" {
		return out, nil
	}
	entries, err := os.ReadDir(storageRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return nil, err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dbPath := filepath.Join(storageRoot, entry.Name(), entry.Name(), "LocalStorage", "localstorage.sqlite3")
		items, err := readLocalStorageDB(dbPath)
		if err != nil {
			return nil, err
		}
		for key, value := range items {
			if value == "" {
				continue
			}
			prev := out[key]
			if prev == "" || (key == "uterm.agent.chats" && len(value) > len(prev)) {
				out[key] = value
			}
		}
	}
	return out, nil
}

// readLocalStorageDB 打开一份 WebKit localStorage，读出键值。
// 这里必须手写 SQL：目标库是 WebKit 自带表，不是本应用 GORM 模型。
func readLocalStorageDB(dbPath string) (map[string]string, error) {
	out := map[string]string{}
	if _, err := os.Stat(dbPath); err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return nil, err
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.Query("SELECT key, value FROM ItemTable")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		var raw []byte
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, err
		}
		out[key] = decodeWebKitValue(raw)
	}
	return out, rows.Err()
}

// decodeWebKitValue 把 WebKit 的 UTF-16 本地值还原成字符串。
func decodeWebKitValue(raw []byte) string {
	if len(raw) >= 2 && len(raw)%2 == 0 {
		zeros := 0
		for i := 1; i < len(raw); i += 2 {
			if raw[i] == 0 {
				zeros++
			}
		}
		if zeros*2 >= len(raw)/2 {
			u16 := make([]uint16, len(raw)/2)
			for i := range u16 {
				u16[i] = uint16(raw[i*2]) | uint16(raw[i*2+1])<<8
			}
			return string(utf16.Decode(u16))
		}
	}
	return string(raw)
}

// chatHasHistory 判断对话 JSON 里是否已有用户提问。
func chatHasHistory(raw string) bool {
	var list []map[string]any
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return false
	}
	for _, chat := range list {
		messages, _ := chat["messages"].([]any)
		for _, item := range messages {
			msg, _ := item.(map[string]any)
			if msg == nil {
				continue
			}
			role, _ := msg["role"].(string)
			text, _ := msg["text"].(string)
			if role == "user" && text != "" {
				return true
			}
		}
	}
	return false
}
