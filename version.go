package main

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed mygo.json
var mygoManifestJSON []byte

// appVersion is read directly from mygo.json so the UI and update checker
// always share a single source of truth with the packaged build version.
var appVersion = loadAppVersion()

func loadAppVersion() string {
	var manifest struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(mygoManifestJSON, &manifest); err == nil {
		if v := strings.TrimPrefix(strings.TrimSpace(manifest.Version), "v"); v != "" {
			return v
		}
	}
	return "0.1.0"
}
