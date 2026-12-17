package main

// /api/cover?u=<spotify image url> — same-origin copy of the album cover, so the
// page can read its pixels (colour extraction + WebGL texture) without CORS taint.
// Only Spotify's image CDNs are allowed.

import (
	"io"
	"net/http"
	neturl "net/url"
	"strings"
)

func allowedCoverHost(h string) bool {
	h = strings.ToLower(h)
	for _, s := range []string{".scdn.co", ".spotifycdn.com"} {
		if strings.HasSuffix(h, s) {
			return true
		}
	}
	return false
}

func coverProxy(w http.ResponseWriter, r *http.Request) {
	u, err := neturl.Parse(r.URL.Query().Get("u"))
	if err != nil || u.Scheme != "https" || !allowedCoverHost(u.Hostname()) {
		http.Error(w, "bad url", 400)
		return
	}
	req, _ := http.NewRequest("GET", u.String(), nil)
	req.Header.Set("User-Agent", browserUA)
	resp, err := hc.Do(req)
	if err != nil {
		http.Error(w, "upstream", 502)
		return
	}
	defer resp.Body.Close()
	ct := resp.Header.Get("Content-Type")
	if resp.StatusCode != 200 || !strings.HasPrefix(ct, "image/") {
		http.Error(w, "upstream", 502)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "max-age=86400")
	io.Copy(w, io.LimitReader(resp.Body, 8<<20))
}
