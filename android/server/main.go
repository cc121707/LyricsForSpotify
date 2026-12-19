// Android backend: the same lyric/cover proxies as the desktop app, served on
// 127.0.0.1 for the app's WebView. scripts/build-apk.sh copies ne.go, qq.go,
// cover.go and the frontend in here before building (they are not committed twice).
package main

import (
	"embed"
	"encoding/json"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"

	qrcode "github.com/skip2/go-qrcode"
)

//go:embed all:frontend
var frontend embed.FS

var appVersion = "0.0.0" // -ldflags "-X main.appVersion=5.5.0"

const updateRepo = "cc121707/LyricsForSpotify"

var (
	authMu sync.Mutex
	auth   = map[string]string{}
	portOK bool
)

// Makes the page think it is the desktop app (window.runtime), minus window controls.
// On a TV, links open as a QR code to scan with a phone (window.showQR, in the page).
const shim = `<script>window.runtime=new Proxy({BrowserOpenURL:u=>{u=String(u);if(document.documentElement.classList.contains('tv')&&window.showQR&&!u.startsWith('https://accounts.spotify.com/'))return showQR(u);window.AndroidRT&&AndroidRT.open(u)},Quit:()=>window.AndroidRT&&AndroidRT.quit()},{get:(t,k)=>t[k]||(()=>Promise.resolve(false))});document.documentElement.classList.add('android');if(window.AndroidRT&&AndroidRT.isTv())document.documentElement.classList.add('tv');</script>`

const donePage = `<!DOCTYPE html><html lang="zh-Hant"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Lyrics for Spotify</title><style>body{margin:0;height:100vh;display:grid;place-items:center;background:#121212;color:#fff;font-family:sans-serif;text-align:center}</style></head><body><main><h1>%s</h1><p>%s</p></main></body></html>`

func main() {
	// Exit when the app goes away (it holds our stdin open).
	go func() { io.Copy(io.Discard, os.Stdin); os.Exit(0) }()

	port := "18899"
	if len(os.Args) > 1 {
		port = os.Args[1]
	}
	if ln, err := net.Listen("tcp", "127.0.0.1:8888"); err == nil {
		portOK = true
		go http.Serve(ln, http.HandlerFunc(callback))
	}
	// TV login from a phone: the GitHub Pages relay sends the phone here over Wi-Fi (/cb only).
	if ln, err := net.Listen("tcp", ":"+lanPort); err == nil {
		go http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/cb" {
				http.NotFound(w, r)
				return
			}
			callback(w, r)
		}))
	}

	assets, _ := fs.Sub(frontend, "frontend")
	files := http.FileServer(http.FS(assets))
	m := http.NewServeMux()
	m.HandleFunc("/api/ne/search", neSearch)
	m.HandleFunc("/api/ne/lyric", neLyric)
	m.HandleFunc("/api/qq/search", qqSearch)
	m.HandleFunc("/api/qq/lyric", qqLyric)
	m.HandleFunc("/api/cover", coverProxy)
	m.HandleFunc("/api/update", updateCheck)
	m.HandleFunc("/api/qr", func(w http.ResponseWriter, r *http.Request) {
		u := r.URL.Query().Get("u")
		if len(u) > 2048 || !(strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://")) {
			http.Error(w, "bad url", 400)
			return
		}
		png, err := qrcode.Encode(u, qrcode.Low, 512)
		if err != nil {
			http.Error(w, "too long", 400)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(png)
	})
	m.HandleFunc("/api/lan", func(w http.ResponseWriter, r *http.Request) {
		addr := ""
		if ip := lanIP(); ip != "" {
			addr = ip + ":" + lanPort
		}
		writeJSON(w, map[string]string{"addr": addr})
	})
	m.HandleFunc("/auth/poll", func(w http.ResponseWriter, r *http.Request) {
		authMu.Lock()
		out := auth
		auth = map[string]string{}
		authMu.Unlock()
		writeJSON(w, out)
	})
	m.HandleFunc("/auth/ready", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, map[string]bool{"ok": portOK}) })
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			files.ServeHTTP(w, r)
			return
		}
		b, _ := fs.ReadFile(assets, "index.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		io.WriteString(w, strings.Replace(string(b), "<head>", "<head>"+shim, 1))
	})
	ln, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		os.Exit(1)
	}
	os.Stdout.WriteString("ready\n")
	http.Serve(ln, m)
}

// Spotify redirects here (http://127.0.0.1:8888/) after login inside the app.
func callback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if q.Get("code") == "" && q.Get("error") == "" {
		io.WriteString(w, strings.Replace(strings.Replace(donePage, "%s", "這個網址是登入用的", 1), "%s", "", 1))
		return
	}
	authMu.Lock()
	auth = map[string]string{"code": q.Get("code"), "state": q.Get("state"), "error": q.Get("error")}
	authMu.Unlock()
	title, msg := "✅ 登入完成", "正在回到 Lyrics for Spotify…"
	if q.Get("error") != "" {
		title = "登入已取消"
	}
	if r.URL.Path == "/cb" {
		msg = "看一下電視，已經可以關閉這一頁了。"
	}
	io.WriteString(w, strings.Replace(strings.Replace(donePage, "%s", title, 1), "%s", msg, 1))
}

const lanPort = "18898"

// lanIP is this device's Wi-Fi/Ethernet IPv4 address (private ranges only).
func lanIP() string {
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			return n.IP.String()
		}
	}
	return ""
}


// /api/update: newest release on GitHub. The APK opens the release page (no one-click install).
func updateCheck(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"current": appVersion}
	req, _ := http.NewRequest("GET", "https://api.github.com/repos/"+updateRepo+"/releases/latest", nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "LyricsForSpotify-Android/"+appVersion)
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
	}
	json.NewDecoder(resp.Body).Decode(&rel)
	latest := strings.TrimLeft(rel.Tag, "vV")
	out["latest"], out["newer"], out["auto"] = latest, newer(latest, appVersion), false
	out["url"] = "https://github.com/" + updateRepo + "/releases/latest"
	writeJSON(w, out)
}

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
