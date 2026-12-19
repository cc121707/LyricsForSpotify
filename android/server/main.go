// Android backend: the same lyric/cover proxies as the desktop app, served on
// 127.0.0.1 for the app's WebView. scripts/build-apk.sh copies ne.go, qq.go,
// cover.go and the frontend in here before building (they are not committed twice).
package main

import (
	"embed"
	"html"
	"encoding/json"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
		"strings"
	"sync"

	qrcode "github.com/skip2/go-qrcode"
)

//go:embed all:frontend
var frontend embed.FS

var appVersion = "0.0.0" // -ldflags "-X main.appVersion=5.5.0"

const updateRepo = "cc121707/LyricsForSpotify"

var (
	authMu  sync.Mutex
	auth    = map[string]string{}
	pending map[string]string // TV login waiting for a phone: challenge, state, scope, redirect, client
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
			switch r.URL.Path {
			case "/cb":
				callback(w, r)
			case "/start":
				start(w, r)
			default:
				http.NotFound(w, r)
			}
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
	m.HandleFunc("/api/update", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, map[string]any{"current": appVersion}) }) // the APK updates itself
	m.HandleFunc("/api/pending", func(w http.ResponseWriter, r *http.Request) {
		var p map[string]string
		if r.Method != "POST" || json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&p) != nil {
			http.Error(w, "bad", 400)
			return
		}
		authMu.Lock()
		pending = p
		authMu.Unlock()
		w.WriteHeader(204)
	})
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
	auth = map[string]string{"code": q.Get("code"), "state": q.Get("state"), "error": q.Get("error"), "client": pending["client"]}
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



var clientRe = regexp.MustCompile(`^[0-9a-fA-F]{32}$`)

// /start (phone, over Wi-Fi): paste the Client ID, then go to Spotify's login page.
func start(w http.ResponseWriter, r *http.Request) {
	authMu.Lock()
	p := pending
	authMu.Unlock()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if p == nil {
		io.WriteString(w, strings.Replace(startPage, "{{BODY}}", `<h1>請先打開電視上的 Lyrics for Spotify</h1><p>電視顯示 QR 碼後，再用手機掃描一次。</p>`, 1))
		return
	}
	cid := strings.TrimSpace(r.URL.Query().Get("client"))
	if cid == "" {
		cid = p["client"]
	}
	if clientRe.MatchString(cid) && r.URL.Query().Get("go") == "1" {
		authMu.Lock()
		pending["client"] = cid
		auth = map[string]string{"client": cid}
		authMu.Unlock()
		q := url.Values{"client_id": {cid}, "response_type": {"code"}, "redirect_uri": {p["redirect"]}, "code_challenge_method": {"S256"}, "code_challenge": {p["challenge"]}, "scope": {p["scope"]}, "state": {p["state"]}}
		http.Redirect(w, r, "https://accounts.spotify.com/authorize?"+q.Encode(), http.StatusFound)
		return
	}
	msg := ""
	if r.URL.Query().Get("go") == "1" {
		msg = `<p class="err">Client ID 應該是 32 個英文或數字，請再確認一次。</p>`
	}
	body := `<h1>登入 Spotify</h1>` + msg + `
<form method="get" action="/start"><input type="hidden" name="go" value="1">
<label>Client ID<input name="client" value="` + html.EscapeString(cid) + `" placeholder="32 個英文或數字" autocomplete="off" required></label>
<button>下一步：登入 Spotify</button></form>
<details><summary>還沒有 Client ID？</summary><ol>
<li>打開 <a href="https://developer.spotify.com/dashboard">Spotify 開發者網站</a>，登入後按「Create app」。</li>
<li>Redirect URIs 加入這兩個（都要）：<code>` + p["redirect"] + `</code><code>http://127.0.0.1:8888/</code></li>
<li>勾選 Web API，儲存後把 Client ID 複製貼到上面。</li></ol></details>`
	io.WriteString(w, strings.Replace(startPage, "{{BODY}}", body, 1))
}

const startPage = `<!DOCTYPE html><html lang="zh-Hant"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Lyrics for Spotify 電視登入</title>
<style>body{margin:0;min-height:100vh;background:#121212;color:#fff;font-family:"Noto Sans TC",system-ui,sans-serif;padding:32px 22px 64px;box-sizing:border-box;line-height:1.6}
h1{font-size:24px;margin:0 0 18px}label{display:block;color:#b3b3b3;font-size:14px}input{display:block;width:100%;box-sizing:border-box;margin:8px 0 16px;padding:14px 16px;border-radius:12px;border:1px solid #3e3e3e;background:#242424;color:#fff;font-size:16px}
button{width:100%;padding:14px;border:0;border-radius:999px;background:#1ed760;color:#121212;font-size:16px;font-weight:700}
details{margin-top:28px;color:#b3b3b3}summary{color:#fff}code{display:block;margin:6px 0;padding:8px 10px;border-radius:8px;background:#242424;color:#fff;word-break:break-all;user-select:all}a{color:#1ed760}.err{color:#ff8a80}
footer{position:fixed;left:0;right:0;bottom:12px;text-align:center;font-size:12px;color:#888}footer a{color:#fff}</style></head>
<body><main>{{BODY}}</main><footer>prod by <a href="https://discord.com/users/305548074980343808">老漢</a></footer></body></html>`
