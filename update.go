package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

// appVersion is set from the git tag at build time (-ldflags "-X main.appVersion=5.3.2").
var appVersion = "5.3.1"

const updateRepo = "cc121707/LyricsForSpotify"

// /api/update: asks GitHub for the latest release. Sends nothing but the request itself.
func updateCheck(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"current": appVersion}
	req, _ := http.NewRequest("GET", "https://api.github.com/repos/"+updateRepo+"/releases/latest", nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "LyricsForSpotify/"+appVersion)
	resp, err := hc.Do(req)
	if err != nil {
		out["error"] = "連不到 GitHub"
		writeJSON(w, out)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		out["error"] = "GitHub 回應 " + strconv.Itoa(resp.StatusCode)
		writeJSON(w, out)
		return
	}
	var rel struct {
		Tag string `json:"tag_name"`
		URL string `json:"html_url"`
	}
	json.NewDecoder(resp.Body).Decode(&rel)
	latest := strings.TrimLeft(rel.Tag, "vV")
	url := rel.URL
	if !strings.HasPrefix(url, "https://github.com/") {
		url = "https://github.com/" + updateRepo + "/releases/latest"
	}
	out["latest"], out["url"], out["newer"] = latest, url, newer(latest, appVersion)
	writeJSON(w, out)
}

// newer reports whether version a > b (dotted numbers; junk counts as 0).
func newer(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		x, y := 0, 0
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}
