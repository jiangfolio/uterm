package update

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsNewer(t *testing.T) {
	if !isNewer("0.1.3", "0.1.2") {
		t.Fatal("0.1.3 应新于 0.1.2")
	}
	if isNewer("0.1.2", "0.1.2") {
		t.Fatal("相同版本不应提示更新")
	}
	if isNewer("0.1.1", "0.1.2") {
		t.Fatal("更旧版本不应提示更新")
	}
	if !isNewer("v1.0.0", "0.9.9") {
		t.Fatal("主版本升高应提示更新")
	}
}

func TestNormalizeVersion(t *testing.T) {
	if got := normalizeVersion("v0.1.2"); got != "0.1.2" {
		t.Fatalf("normalizeVersion(v0.1.2) = %q", got)
	}
	if got := normalizeVersion("0.1.2-beta"); got != "" {
		t.Fatalf("预发布标签应丢弃，得到 %q", got)
	}
}

func TestSafeReleaseURL(t *testing.T) {
	ok := "https://github.com/jiangfolio/uterm/releases/tag/v0.1.3"
	if got := safeReleaseURL(ok); got != ok {
		t.Fatalf("合法发布页被改写: %q", got)
	}
	if got := safeReleaseURL("https://evil.example/releases"); got != releasesPageURL {
		t.Fatalf("外部地址应回落到官方发布页，得到 %q", got)
	}
}

func TestFetchLatestMarksUpdate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("缺少 User-Agent")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v9.9.9","html_url":"https://github.com/jiangfolio/uterm/releases/tag/v9.9.9","draft":false,"prerelease":false}`))
	}))
	defer server.Close()

	svc := NewService()
	svc.latestURL = server.URL
	status, err := svc.fetchLatest()
	if err != nil {
		t.Fatal(err)
	}
	if status.LatestVersion != "9.9.9" || !status.HasUpdate {
		t.Fatalf("未识别到新版本: %+v", status)
	}
}

func TestFetchLatestIgnoresPrerelease(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v9.9.9","html_url":"https://github.com/jiangfolio/uterm/releases/tag/v9.9.9","draft":false,"prerelease":true}`))
	}))
	defer server.Close()

	svc := NewService()
	svc.latestURL = server.URL
	status, err := svc.fetchLatest()
	if err != nil {
		t.Fatal(err)
	}
	if status.HasUpdate || status.LatestVersion != "" {
		t.Fatalf("预发布不应提示更新: %+v", status)
	}
}
