package main

// QQ 音樂 (QQ Music) — public, no-login endpoints used by many open-source lyric
// tools. Unofficial: they may change or be rate-limited at any time, so every
// failure just returns an empty result and the app falls back to other sources.

import (
	"bytes"
	"encoding/json"
	"html"
	"io"
	"net/http"
	neturl "net/url"
	"regexp"
	"strings"
)

var (
	qqSearchBase = "https://u.y.qq.com/cgi-bin/musicu.fcg"
	qqOldSearch  = "https://c.y.qq.com/soso/fcgi-bin/client_search_cp"
	qqLyricBase  = "https://c.y.qq.com/lyric/fcgi-bin/fcg_query_lyric_new.fcg"
	qqMid        = regexp.MustCompile(`^[0-9A-Za-z]{6,20}$`)
)

func qqReq(method, u string, body []byte) ([]byte, error) {
	var rd *bytes.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	var req *http.Request
	var err error
	if rd != nil {
		req, err = http.NewRequest(method, u, rd)
	} else {
		req, err = http.NewRequest(method, u, nil)
	}
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", browserUA)
	req.Header.Set("Referer", "https://y.qq.com/")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(io.LimitReader(resp.Body, 4<<20))
}

type qqSinger struct {
	Name string `json:"name"`
}

func joinSingers(ss []qqSinger) string {
	n := make([]string, 0, len(ss))
	for _, s := range ss {
		n = append(n, s.Name)
	}
	return strings.Join(n, " / ")
}

// qqSearch → [{id (songmid), name, artist, album, duration(sec)}]
func qqSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	out := []neSong{}
	if q == "" || len(q) > 200 {
		writeJSON(w, out)
		return
	}
	// 1) current desktop search API
	payload, _ := json.Marshal(map[string]any{"req": map[string]any{
		"module": "music.search.SearchCgiService", "method": "DoSearchForQQMusicDesktop",
		"param": map[string]any{"query": q, "num_per_page": 15, "page_num": 1, "search_type": 0},
	}})
	if b, err := qqReq("POST", qqSearchBase, payload); err == nil {
		var res struct {
			Req struct {
				Data struct {
					Body struct {
						Song struct {
							List []struct {
								Mid    string     `json:"mid"`
								Name   string     `json:"name"`
								Singer []qqSinger `json:"singer"`
								Album  struct {
									Name string `json:"name"`
								} `json:"album"`
								Interval float64 `json:"interval"`
							} `json:"list"`
						} `json:"song"`
					} `json:"body"`
				} `json:"data"`
			} `json:"req"`
		}
		if json.Unmarshal(b, &res) == nil {
			for _, s := range res.Req.Data.Body.Song.List {
				out = append(out, neSong{s.Mid, s.Name, joinSingers(s.Singer), s.Album.Name, s.Interval})
			}
		}
	}
	// 2) older search API as a fallback
	if len(out) == 0 {
		u := qqOldSearch + "?" + neturl.Values{"w": {q}, "format": {"json"}, "p": {"1"}, "n": {"15"}, "cr": {"1"}}.Encode()
		if b, err := qqReq("GET", u, nil); err == nil {
			var res struct {
				Data struct {
					Song struct {
						List []struct {
							Songmid   string     `json:"songmid"`
							Songname  string     `json:"songname"`
							Singer    []qqSinger `json:"singer"`
							Albumname string     `json:"albumname"`
							Interval  float64    `json:"interval"`
						} `json:"list"`
					} `json:"song"`
				} `json:"data"`
			}
			if json.Unmarshal(b, &res) == nil {
				for _, s := range res.Data.Song.List {
					out = append(out, neSong{s.Songmid, s.Songname, joinSingers(s.Singer), s.Albumname, s.Interval})
				}
			}
		}
	}
	writeJSON(w, out)
}

// qqLyric → {lrc, tlyric}
func qqLyric(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if !qqMid.MatchString(id) {
		http.Error(w, "bad id", 400)
		return
	}
	u := qqLyricBase + "?" + neturl.Values{"songmid": {id}, "format": {"json"}, "nobase64": {"1"}, "g_tk": {"5381"}}.Encode()
	b, err := qqReq("GET", u, nil)
	if err != nil {
		http.Error(w, "upstream", 502)
		return
	}
	// some responses are wrapped as JSONP: MusicJsonCallback({...})
	if i := bytes.IndexByte(b, '{'); i > 0 {
		b = b[i:]
		if j := bytes.LastIndexByte(b, '}'); j >= 0 {
			b = b[:j+1]
		}
	}
	var res struct {
		Lyric string `json:"lyric"`
		Trans string `json:"trans"`
	}
	json.Unmarshal(b, &res)
	clean := func(s string) string { return html.UnescapeString(html.UnescapeString(s)) }
	writeJSON(w, map[string]any{"lrc": clean(res.Lyric), "tlyric": clean(res.Trans), "instrumental": false})
}
