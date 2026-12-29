package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tonycody/ikuai-guardian/backend/internal/config"
)

const (
	githubRepo       = "tonycody/ikuai-guardian"
	versionCacheTTL  = 6 * time.Hour
	versionFetchHTTP = 5 * time.Second
)

type VersionCheckResult struct {
	CurrentVersion string    `json:"current_version"`
	LatestVersion  string    `json:"latest_version"`
	HasUpdate      bool      `json:"has_update"`
	ReleaseURL     string    `json:"release_url"`
	CheckedAt      time.Time `json:"checked_at"`
	Error          string    `json:"error,omitempty"`
}

type VersionHandler struct {
	cfg        *config.Config
	httpClient *http.Client
	mu         sync.Mutex
	cached     *VersionCheckResult
}

func NewVersionHandler(cfg *config.Config) *VersionHandler {
	return &VersionHandler{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: versionFetchHTTP,
		},
	}
}

func (h *VersionHandler) Check(c *gin.Context) {
	forceRefresh := c.Query("refresh") == "true"

	h.mu.Lock()
	if !forceRefresh && h.cached != nil && time.Since(h.cached.CheckedAt) < versionCacheTTL {
		res := *h.cached
		h.mu.Unlock()
		OK(c, res)
		return
	}
	h.mu.Unlock()

	latest, releaseURL, err := h.fetchLatestVersion(c.Request.Context())
	now := time.Now()
	res := VersionCheckResult{
		CurrentVersion: h.cfg.Version,
		LatestVersion:  latest,
		HasUpdate:      latest != "" && compareSemver(latest, h.cfg.Version) > 0,
		ReleaseURL:     releaseURL,
		CheckedAt:      now,
	}
	if err != nil {
		res.Error = err.Error()
		res.HasUpdate = false
	}

	h.mu.Lock()
	// 仅在检测成功时缓存完整 TTL；失败不长时间缓存，方便网络恢复后自动重检
	if err == nil {
		resCopy := res
		h.cached = &resCopy
	}
	h.mu.Unlock()

	OK(c, res)
}

func (h *VersionHandler) fetchLatestVersion(ctx context.Context) (string, string, error) {
	// 1. 优先查询 GitHub Releases Latest
	relURL := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", githubRepo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, relURL, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ikuai-guardian/"+h.cfg.Version)

	resp, err := h.httpClient.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("连接 GitHub 检测新版本失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		var rel struct {
			TagName string `json:"tag_name"`
			HTMLURL string `json:"html_url"`
		}
		if decErr := json.NewDecoder(resp.Body).Decode(&rel); decErr == nil && strings.TrimSpace(rel.TagName) != "" {
			clean := cleanVersion(rel.TagName)
			url := rel.HTMLURL
			if url == "" {
				url = fmt.Sprintf("https://github.com/%s/releases/tag/%s", githubRepo, rel.TagName)
			}
			return clean, url, nil
		}
	}

	// 2. 若仓库尚未发布 Release（404），降级读取最新语义化 Tag
	tagsURL := fmt.Sprintf("https://api.github.com/repos/%s/tags?per_page=10", githubRepo)
	req2, err := http.NewRequestWithContext(ctx, http.MethodGet, tagsURL, nil)
	if err != nil {
		return "", "", err
	}
	req2.Header.Set("Accept", "application/vnd.github+json")
	req2.Header.Set("User-Agent", "ikuai-guardian/"+h.cfg.Version)

	resp2, err := h.httpClient.Do(req2)
	if err != nil {
		return "", "", fmt.Errorf("查询版本标签失败: %w", err)
	}
	defer resp2.Body.Close()

	if resp2.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("GitHub API 返回状态码 %d", resp2.StatusCode)
	}

	var tags []struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(resp2.Body).Decode(&tags); err != nil {
		return "", "", err
	}

	bestRaw := ""
	bestClean := ""
	for _, t := range tags {
		c := cleanVersion(t.Name)
		if !isSemverLike(c) {
			continue
		}
		if bestClean == "" || compareSemver(c, bestClean) > 0 {
			bestClean = c
			bestRaw = t.Name
		}
	}
	if bestClean == "" {
		return "", fmt.Sprintf("https://github.com/%s/releases", githubRepo), nil
	}
	return bestClean, fmt.Sprintf("https://github.com/%s/releases/tag/%s", githubRepo, bestRaw), nil
}

func cleanVersion(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	if idx := strings.IndexAny(s, "-+"); idx > 0 {
		s = s[:idx]
	}
	return s
}

func isSemverLike(v string) bool {
	parts := strings.Split(v, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return false
	}
	for _, p := range parts {
		if _, err := strconv.Atoi(p); err != nil {
			return false
		}
	}
	return true
}

// compareSemver 比较两个语义化版本号：a > b 返回 1，a < b 返回 -1，相等返回 0。
func compareSemver(a, b string) int {
	pa := parseSemverParts(cleanVersion(a))
	pb := parseSemverParts(cleanVersion(b))
	for i := 0; i < 3; i++ {
		if pa[i] > pb[i] {
			return 1
		}
		if pa[i] < pb[i] {
			return -1
		}
	}
	return 0
}

func parseSemverParts(v string) [3]int {
	var out [3]int
	parts := strings.Split(v, ".")
	for i := 0; i < len(parts) && i < 3; i++ {
		n, _ := strconv.Atoi(parts[i])
		out[i] = n
	}
	return out
}
