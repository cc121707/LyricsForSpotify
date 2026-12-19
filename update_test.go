package main

import "testing"

func TestSha256Hex(t *testing.T) {
	ok := "sha256:EE0F03C96D94097A912B820A9A06E666C223C848D2798C3DED57C7F6D8657107"
	if got := sha256Hex(ok); got != "ee0f03c96d94097a912b820a9a06e666c223c848d2798c3ded57c7f6d8657107" {
		t.Fatalf("valid digest rejected: %q", got)
	}
	for _, bad := range []string{"", "sha256:", "sha256:zz", "md5:ee0f03c96d94097a912b820a9a06e666", "ee0f03c96d94097a912b820a9a06e666c223c848d2798c3ded57c7f6d8657107", "sha256:ee0f"} {
		if sha256Hex(bad) != "" {
			t.Fatalf("bad digest accepted: %q", bad)
		}
	}
}

func TestSetupAssetNeedsDigest(t *testing.T) {
	rel := &release{}
	rel.Assets = append(rel.Assets, struct {
		Name   string `json:"name"`
		URL    string `json:"browser_download_url"`
		Size   int64  `json:"size"`
		Digest string `json:"digest"`
	}{"LyricsForSpotify-v9.9.9-Setup.zip", "https://github.com/" + updateRepo + "/releases/download/v9.9.9/LyricsForSpotify-v9.9.9-Setup.zip", 1, ""})
	if u, _, _ := setupAsset(rel); u != "" {
		t.Fatal("asset without digest must not auto-update")
	}
	rel.Assets[0].Digest = "sha256:ee0f03c96d94097a912b820a9a06e666c223c848d2798c3ded57c7f6d8657107"
	if u, _, sum := setupAsset(rel); u == "" || sum == "" {
		t.Fatal("asset with digest rejected")
	}
}
