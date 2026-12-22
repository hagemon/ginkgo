package ftpapp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"
)

var githubAPIBase = "https://api.github.com"

type githubReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

type githubRelease struct {
	TagName string               `json:"tag_name"`
	HTMLURL string               `json:"html_url"`
	Draft   bool                 `json:"draft"`
	Assets  []githubReleaseAsset `json:"assets"`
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
			Checked:        true,
			IsLatest:       true,
			CurrentVersion: cur,
			LatestVersion:  cur,
			HasUpdate:      false,
			Message:        fmt.Sprintf("当前已是最新版本 (v%s)", cur),
		}
	}

	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	apiURL := fmt.Sprintf("%s/repos/%s/releases/latest", strings.TrimRight(githubAPIBase, "/"), repo)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, apiURL, nil)
	if err != nil {
		return UpdateCheckResult{
			Checked:        true,
			CurrentVersion: cur,
			LatestVersion:  cur,
			Error:          err.Error(),
			Message:        "检查更新失败：" + err.Error(),
		}
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Ginkgo/"+cur)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return UpdateCheckResult{
			Checked:        true,
			CurrentVersion: cur,
			LatestVersion:  cur,
			Error:          err.Error(),
			Message:        "检查更新失败：" + err.Error(),
		}
	}
	defer resp.Body.Close()

	// 404 means the repository has no published non-draft releases yet.
	if resp.StatusCode == http.StatusNotFound {
		return UpdateCheckResult{
			Checked:        true,
			IsLatest:       true,
			CurrentVersion: cur,
			LatestVersion:  cur,
			HasUpdate:      false,
			Message:        fmt.Sprintf("当前已是最新版本 (v%s)", cur),
		}
	}
	if resp.StatusCode != http.StatusOK {
		errMsg := fmt.Sprintf("HTTP %d", resp.StatusCode)
		return UpdateCheckResult{
			Checked:        true,
			CurrentVersion: cur,
			LatestVersion:  cur,
			Error:          errMsg,
			Message:        fmt.Sprintf("检查更新失败 (%s)", errMsg),
		}
	}

	var rel githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return UpdateCheckResult{
			Checked:        true,
			CurrentVersion: cur,
			LatestVersion:  cur,
			Error:          err.Error(),
			Message:        "解析版本信息失败",
		}
	}

	latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	if latest == "" || compareSemver(latest, cur) <= 0 {
		shownLatest := latest
		if shownLatest == "" {
			shownLatest = cur
		}
		return UpdateCheckResult{
			Checked:        true,
			IsLatest:       true,
			CurrentVersion: cur,
			LatestVersion:  shownLatest,
			HasUpdate:      false,
			ReleaseURL:     rel.HTMLURL,
			Message:        fmt.Sprintf("当前已是最新版本 (v%s)", cur),
		}
	}

	res := UpdateCheckResult{
		Checked:        true,
		IsLatest:       false,
		CurrentVersion: cur,
		LatestVersion:  latest,
		HasUpdate:      true,
		ReleaseURL:     rel.HTMLURL,
		Message:        fmt.Sprintf("发现新版本 v%s（当前 v%s）", latest, cur),
	}
	if asset := selectReleaseAsset(rel.Assets, runtime.GOOS, runtime.GOARCH); asset != nil {
		res.AssetName = asset.Name
		res.DownloadURL = asset.BrowserDownloadURL
		res.AssetSize = asset.Size
	}
	return res
}

func selectReleaseAsset(assets []githubReleaseAsset, goos, goarch string) *githubReleaseAsset {
	var wantExt string
	var preferTokens []string
	switch goos {
	case "darwin":
		wantExt = ".dmg"
		if goarch == "arm64" {
			preferTokens = []string{"macos-arm64", "arm64"}
		} else {
			preferTokens = []string{"macos-amd64", "amd64", "x64"}
		}
	case "windows":
		wantExt = ".exe"
		preferTokens = []string{"windows-amd64", "amd64", "windows"}
	case "linux":
		wantExt = ".zip"
		preferTokens = []string{"linux-amd64", "linux"}
	default:
		return nil
	}

	var fallback *githubReleaseAsset
	for i := range assets {
		a := &assets[i]
		if a.BrowserDownloadURL == "" {
			continue
		}
		lower := strings.ToLower(a.Name)
		if !strings.HasSuffix(lower, wantExt) {
			continue
		}
		if fallback == nil {
			fallback = a
		}
		for _, tok := range preferTokens {
			if strings.Contains(lower, tok) {
				return a
			}
		}
	}
	return fallback
}

// compareSemver compares two semantic version strings (with optional leading 'v' and prerelease suffix).
// Returns 1 if a > b, -1 if a < b, and 0 if equal.
func compareSemver(a, b string) int {
	pa, preA := parseSemverParts(a)
	pb, preB := parseSemverParts(b)
	for i := 0; i < 3; i++ {
		if pa[i] < pb[i] {
			return -1
		}
		if pa[i] > pb[i] {
			return 1
		}
	}
	// Stable release is newer than a prerelease with the same major.minor.patch.
	if preA == preB {
		return 0
	}
	if preA == "" {
		return 1
	}
	if preB == "" {
		return -1
	}
	return strings.Compare(preA, preB)
}

func parseSemverParts(v string) ([3]int, string) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if idx := strings.IndexByte(v, '+'); idx >= 0 {
		v = v[:idx]
	}
	pre := ""
	if idx := strings.IndexByte(v, '-'); idx >= 0 {
		pre = v[idx+1:]
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	var out [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		n, _ := strconv.Atoi(parts[i])
		out[i] = n
	}
	return out, pre
}
