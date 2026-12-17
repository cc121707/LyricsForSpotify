package main

import (
	"encoding/json"
	"io"
	"net/http"
	neturl "net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// NetEase (網易雲) base URL; a variable so tests can point it at a mock.
var neBase = "https://music.163.com"

var hc = &http.Client{Timeout: 8 * time.Second}

const browserUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36"

func neReq(method, u string, body io.Reader) ([]byte, error) {
	req, err := http.NewRequest(method, u, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", browserUA)
	req.Header.Set("Referer", "https://music.163.com/")
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(io.LimitReader(resp.Body, 4<<20))
}

type neSong struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Artist   string  `json:"artist"`
	Album    string  `json:"album"`
	Duration float64 `json:"duration"`
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}

func neSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	out := []neSong{}
	if q == "" || len(q) > 200 {
		writeJSON(w, out)
		return
	}
	form := neturl.Values{"s": {q}, "type": {"1"}, "limit": {"15"}, "offset": {"0"}}
	b, err := neReq("POST", neBase+"/api/search/get", strings.NewReader(form.Encode()))
	if err != nil {
		http.Error(w, "upstream", 502)
		return
	}
	var res struct {
		Result struct {
			Songs []struct {
				ID      int64  `json:"id"`
				Name    string `json:"name"`
				Artists []struct {
					Name string `json:"name"`
				} `json:"artists"`
				Album struct {
					Name string `json:"name"`
				} `json:"album"`
				Duration int64 `json:"duration"`
			} `json:"songs"`
		} `json:"result"`
	}
	json.Unmarshal(b, &res)
	for _, s := range res.Result.Songs {
		names := make([]string, 0, len(s.Artists))
		for _, a := range s.Artists {
			names = append(names, a.Name)
		}
		out = append(out, neSong{strconv.FormatInt(s.ID, 10), s.Name, strings.Join(names, " / "), s.Album.Name, float64(s.Duration) / 1000})
	}
	writeJSON(w, out)
}

var digits = regexp.MustCompile(`^\d{1,20}$`)

func neLyric(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if !digits.MatchString(id) {
		http.Error(w, "bad id", 400)
		return
	}
	b, err := neReq("GET", neBase+"/api/song/lyric?id="+id+"&lv=1&tv=-1&kv=1", nil)
	if err != nil {
		http.Error(w, "upstream", 502)
		return
	}
	var res struct {
		Lrc struct {
			Lyric string `json:"lyric"`
		} `json:"lrc"`
		Tlyric struct {
			Lyric string `json:"lyric"`
		} `json:"tlyric"`
		PureMusic bool `json:"pureMusic"`
	}
	json.Unmarshal(b, &res)
	writeJSON(w, map[string]any{"lrc": res.Lrc.Lyric, "tlyric": res.Tlyric.Lyric, "instrumental": res.PureMusic})
}
