package update

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"uterm/internal/version"
)

const (
	latestReleaseURL = "https://api.github.com/repos/jiangfolio/uterm/releases/latest"
	releasesPageURL  = "https://github.com/jiangfolio/uterm/releases"
	releaseURLPrefix = "https://github.com/jiangfolio/uterm/"
	checkTimeout     = 8 * time.Second
	cacheTTL         = 10 * time.Minute
	maxBodyBytes     = 1 << 20
	maxTagLen        = 32
)

// Status 当前版本与 GitHub 最新正式版的比较结果。
type Status struct {
	CurrentVersion string `json:"current_version"`
	LatestVersion  string `json:"latest_version"`
	HasUpdate      bool   `json:"has_update"`
	ReleaseURL     string `json:"release_url"`
}

// githubRelease 只取检查更新需要的 GitHub 字段。
type githubRelease struct {
	TagName    string `json:"tag_name"`
	HTMLURL    string `json:"html_url"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

// Service 检查 GitHub Releases 是否有新版本。
type Service struct {
	client    *http.Client
	latestURL string
	mu        sync.Mutex
	cached    Status
	cachedAt  time.Time
}

// NewService 创建更新检查服务。
func NewService() *Service {
	return &Service{
		client: &http.Client{
			Timeout: checkTimeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 3 {
					return fmt.Errorf("重定向次数过多")
				}
				if req.URL == nil || !allowedGitHubHost(req.URL.Host) {
					return fmt.Errorf("拒绝跳转到非 GitHub 地址")
				}
				return nil
			},
		},
		latestURL: latestReleaseURL,
	}
}

// GetVersion 返回当前应用版本，不访问网络。
func (s *Service) GetVersion() string {
	return version.Current
}

// Check 拉取 GitHub 最新正式版，并与当前版本比较。
func (s *Service) Check() (Status, error) {
	// 1. 命中未过期缓存则直接返回，避免多窗口重复请求
	// 2. 请求 GitHub Releases latest，忽略草稿和预发布
	// 3. 解析版本号并判断是否比当前更新
	current := emptyStatus()
	s.mu.Lock()
	if !s.cachedAt.IsZero() && time.Since(s.cachedAt) < cacheTTL && s.cached.CurrentVersion == version.Current {
		cached := s.cached
		s.mu.Unlock()
		return cached, nil
	}
	s.mu.Unlock()

	status, err := s.fetchLatest()
	if err != nil {
		log.Printf("检查更新失败: %v", err)
		return current, err
	}

	s.mu.Lock()
	s.cached = status
	s.cachedAt = time.Now()
	s.mu.Unlock()
	return status, nil
}

// emptyStatus 返回仅含当前版本的检查结果。
func emptyStatus() Status {
	return Status{
		CurrentVersion: version.Current,
		ReleaseURL:     releasesPageURL,
	}
}

// fetchLatest 向 GitHub 拉取最新正式版并生成比较结果。
func (s *Service) fetchLatest() (Status, error) {
	// 1. 带上 GitHub 要求的请求头发起请求
	// 2. 限制响应体积后再解析 tag 与发布页
	// 3. 草稿、预发布或非法版本号不提示更新
	status := emptyStatus()
	req, err := http.NewRequest(http.MethodGet, s.latestURL, nil)
	if err != nil {
		return status, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "UTerm/"+version.Current)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	resp, err := s.client.Do(req)
	if err != nil {
		return status, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return status, fmt.Errorf("GitHub 返回 %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	if err != nil {
		return status, err
	}
	if len(body) > maxBodyBytes {
		return status, fmt.Errorf("GitHub 响应过大")
	}
	var release githubRelease
	if err := json.Unmarshal(body, &release); err != nil {
		return status, err
	}
	if release.Draft || release.Prerelease {
		return status, nil
	}
	latest := normalizeVersion(release.TagName)
	if latest == "" {
		return status, fmt.Errorf("无法解析最新版本号")
	}
	status.LatestVersion = latest
	status.HasUpdate = isNewer(latest, version.Current)
	status.ReleaseURL = safeReleaseURL(release.HTMLURL)
	return status, nil
}

// allowedGitHubHost 只允许 GitHub 官方域名，防止检查更新被重定向到其它站点。
func allowedGitHubHost(host string) bool {
	name := strings.ToLower(strings.TrimSpace(host))
	return name == "api.github.com" || name == "github.com"
}

// safeReleaseURL 只接受本仓库的 GitHub 发布页，其它地址回落到官方 Releases。
func safeReleaseURL(raw string) string {
	text := strings.TrimSpace(raw)
	parsed, err := url.Parse(text)
	if err != nil || parsed.Scheme != "https" || parsed.Host != "github.com" {
		return releasesPageURL
	}
	if !strings.HasPrefix(text, releaseURLPrefix) {
		return releasesPageURL
	}
	return text
}

// normalizeVersion 去掉 v 前缀，只接受 x.y.z。
func normalizeVersion(raw string) string {
	text := strings.TrimSpace(raw)
	text = strings.TrimPrefix(text, "v")
	text = strings.TrimPrefix(text, "V")
	if len(text) == 0 || len(text) > maxTagLen {
		return ""
	}
	if _, _, _, ok := parseSemver(text); !ok {
		return ""
	}
	return text
}

// parseSemver 把 x.y.z 拆成三个非负整数。
func parseSemver(raw string) (int, int, int, bool) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return 0, 0, 0, false
	}
	nums := [3]int{}
	for i, part := range parts {
		if part == "" {
			return 0, 0, 0, false
		}
		n := 0
		for _, ch := range part {
			if ch < '0' || ch > '9' {
				return 0, 0, 0, false
			}
			n = n*10 + int(ch-'0')
			if n > 1000000 {
				return 0, 0, 0, false
			}
		}
		nums[i] = n
	}
	return nums[0], nums[1], nums[2], true
}

// isNewer 判断 latest 是否严格新于 current。
func isNewer(latest, current string) bool {
	lMajor, lMinor, lPatch, lOK := parseSemver(normalizeVersion(latest))
	cMajor, cMinor, cPatch, cOK := parseSemver(normalizeVersion(current))
	if !lOK || !cOK {
		return false
	}
	if lMajor != cMajor {
		return lMajor > cMajor
	}
	if lMinor != cMinor {
		return lMinor > cMinor
	}
	return lPatch > cPatch
}
