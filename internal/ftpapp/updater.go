package ftpapp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type githubRelease struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
}

func checkGitHubUpdates(ctx context.Context, currentVersion, repo string) UpdateCheckResult {
	cur := strings.TrimPrefix(strings.TrimSpace(currentVersion), "v")
	if cur == "" {
		cur = "0.1.0"
	}
	repo = strings.TrimSpace(repo)
	repo = strings.TrimPrefix(repo, "https://github.com/")
	repo = strings.TrimPrefix(repo, "http://github.com/")
	repo = strings.Trim(repo, "/")

	if repo == "" || !strings.Contains(repo, "/") {
		return UpdateCheckResult{
			CurrentVersion: cur,
			LatestVersion:  cur,
			HasUpdate:      false,
			Message:        fmt.Sprintf("当前已是最新版本 (v%s)", cur),
		}
	}

	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", repo)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, apiURL, nil)
	if err != nil {
		return UpdateCheckResult{
			CurrentVersion: cur,
			LatestVersion:  cur,
			HasUpdate:      false,
			Message:        fmt.Sprintf("当前已是最新版本 (v%s)", cur),
		}
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Ginkgo/"+cur)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return UpdateCheckResult{
			CurrentVersion: cur,
			LatestVersion:  cur,
			HasUpdate:      false,
			Message:        "检查更新失败：" + err.Error(),
		}
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return UpdateCheckResult{
			CurrentVersion: cur,
			LatestVersion:  cur,
			HasUpdate:      false,
			Message:        fmt.Sprintf("当前已是最新版本 (v%s)", cur),
		}
	}
	if resp.StatusCode != http.StatusOK {
		return UpdateCheckResult{
			CurrentVersion: cur,
			LatestVersion:  cur,
			HasUpdate:      false,
			Message:        fmt.Sprintf("检查更新失败 (HTTP %d)", resp.StatusCode),
		}
	}

	var rel githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return UpdateCheckResult{
			CurrentVersion: cur,
			LatestVersion:  cur,
			HasUpdate:      false,
			Message:        "解析版本信息失败",
		}
	}

	latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	if latest == "" || compareSemver(latest, cur) <= 0 {
		return UpdateCheckResult{
			CurrentVersion: cur,
			LatestVersion:  cur,
			HasUpdate:      false,
			ReleaseURL:     rel.HTMLURL,
			Message:        fmt.Sprintf("当前已是最新版本 (v%s)", cur),
		}
	}

	return UpdateCheckResult{
		CurrentVersion: cur,
		LatestVersion:  latest,
		HasUpdate:      true,
		ReleaseURL:     rel.HTMLURL,
		Message:        fmt.Sprintf("发现新版本 v%s（当前 v%s）", latest, cur),
	}
}

func compareSemver(a, b string) int {
	pa := parseSemverParts(a)
	pb := parseSemverParts(b)
	for i := 0; i < 3; i++ {
		if pa[i] < pb[i] {
			return -1
		}
		if pa[i] > pb[i] {
			return 1
		}
	}
	return 0
}

func parseSemverParts(v string) [3]int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if idx := strings.IndexAny(v, "-+"); idx >= 0 {
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	var out [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		n, _ := strconv.Atoi(parts[i])
		out[i] = n
	}
	return out
}
