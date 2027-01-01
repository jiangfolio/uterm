package settings

import (
	"path/filepath"
	"testing"

	"uterm/internal/store"
)

func TestPrefWhitelist(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "uterm.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	svc := NewService(st)

	if err := svc.SetPref("app_settings", "{}"); err == nil {
		t.Fatal("应用配置键不应通过偏好接口写入")
	}
	if err := svc.SetPref("uterm.agent.mode", "qa"); err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetPref("uterm.agent.mode")
	if err != nil {
		t.Fatal(err)
	}
	if got != "qa" {
		t.Fatalf("GetPref = %q", got)
	}
	all, err := svc.ListPrefs()
	if err != nil {
		t.Fatal(err)
	}
	if all["uterm.agent.mode"] != "qa" {
		t.Fatalf("ListPrefs = %#v", all)
	}
	if _, ok := all["app_settings"]; ok {
		t.Fatal("ListPrefs 不应返回应用配置")
	}
}

func TestDecodeWebKitValue(t *testing.T) {
	raw := []byte{'h', 0, 'i', 0, 'g', 0, 'h', 0}
	if got := decodeWebKitValue(raw); got != "high" {
		t.Fatalf("decodeWebKitValue = %q", got)
	}
}
