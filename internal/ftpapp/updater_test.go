package ftpapp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheckGitHubUpdates(t *testing.T) {
	var status int
	var payload githubRelease

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/hagemon/ginkgo/releases/latest" {
			t.Errorf("unexpected API path: %s", r.URL.Path)
		}
		w.WriteHeader(status)
		if status == http.StatusOK {
			_ = json.NewEncoder(w).Encode(payload)
		}
	}))
	defer srv.Close()

	prevBase := githubAPIBase
	githubAPIBase = srv.URL
	defer func() { githubAPIBase = prevBase }()

	// 1. Current version matches latest release -> IsLatest=true, HasUpdate=false.
	status = http.StatusOK
	payload = githubRelease{TagName: "v0.1.0", HTMLURL: "https://github.com/hagemon/ginkgo/releases/tag/v0.1.0"}
	res := checkGitHubUpdates(context.Background(), "0.1.0", "hagemon/ginkgo")
	if !res.Checked || !res.IsLatest || res.HasUpdate || res.Error != "" {
		t.Fatalf("expected up-to-date result, got %+v", res)
	}

	// 2. Newer release available -> HasUpdate=true, ReleaseURL and platform asset set.
	payload = githubRelease{
		TagName: "v0.2.0",
		HTMLURL: "https://github.com/hagemon/ginkgo/releases/tag/v0.2.0",
		Assets: []githubReleaseAsset{
			{Name: "ginkgo-0.2.0-macos-arm64.dmg", BrowserDownloadURL: "https://example.com/macos.dmg", Size: 6000000},
			{Name: "ginkgo-0.2.0-windows-amd64.exe", BrowserDownloadURL: "https://example.com/win.exe", Size: 16000000},
			{Name: "ginkgo-0.2.0-linux-amd64.zip", BrowserDownloadURL: "https://example.com/linux.zip", Size: 6500000},
		},
	}
	res = checkGitHubUpdates(context.Background(), "0.1.0", "hagemon/ginkgo")
	if !res.Checked || res.IsLatest || !res.HasUpdate || res.LatestVersion != "0.2.0" || res.ReleaseURL != payload.HTMLURL {
		t.Fatalf("expected update available result, got %+v", res)
	}
	if a := selectReleaseAsset(payload.Assets, "darwin", "arm64"); a == nil || a.Name != "ginkgo-0.2.0-macos-arm64.dmg" {
		t.Fatalf("unexpected darwin asset: %+v", a)
	}
	if a := selectReleaseAsset(payload.Assets, "windows", "amd64"); a == nil || a.Name != "ginkgo-0.2.0-windows-amd64.exe" {
		t.Fatalf("unexpected windows asset: %+v", a)
	}
	if a := selectReleaseAsset(payload.Assets, "linux", "amd64"); a == nil || a.Name != "ginkgo-0.2.0-linux-amd64.zip" {
		t.Fatalf("unexpected linux asset: %+v", a)
	}

	// 3. Prerelease current vs stable latest of same core version -> HasUpdate=true.
	payload = githubRelease{TagName: "v0.2.0", HTMLURL: "https://github.com/hagemon/ginkgo/releases/tag/v0.2.0"}
	res = checkGitHubUpdates(context.Background(), "0.2.0-beta.1", "hagemon/ginkgo")
	if !res.HasUpdate || res.IsLatest {
		t.Fatalf("expected stable v0.2.0 to be newer than v0.2.0-beta.1, got %+v", res)
	}

	// 4. Local dev build ahead of latest release -> IsLatest=true, HasUpdate=false.
	payload = githubRelease{TagName: "v0.1.0", HTMLURL: "https://github.com/hagemon/ginkgo/releases/tag/v0.1.0"}
	res = checkGitHubUpdates(context.Background(), "0.3.0", "hagemon/ginkgo")
	if !res.IsLatest || res.HasUpdate {
		t.Fatalf("expected dev build v0.3.0 to report up-to-date against v0.1.0, got %+v", res)
	}

	// 5. 404 (no published releases) -> IsLatest=true without error.
	status = http.StatusNotFound
	res = checkGitHubUpdates(context.Background(), "0.1.0", "hagemon/ginkgo")
	if !res.IsLatest || res.HasUpdate || res.Error != "" {
		t.Fatalf("expected 404 to report up-to-date cleanly, got %+v", res)
	}

	// 6. Server error -> Error populated, NOT marked IsLatest.
	status = http.StatusInternalServerError
	res = checkGitHubUpdates(context.Background(), "0.1.0", "hagemon/ginkgo")
	if res.Error == "" || res.IsLatest || res.HasUpdate {
		t.Fatalf("expected error state on HTTP 500, got %+v", res)
	}
}
