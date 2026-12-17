// Lyrics for Spotify — native Windows app (Wails v2 + WebView2).
//
// The UI (frontend/index.html) is served by Wails' asset server, so the Wails JS
// runtime (window drag/resize, always-on-top, etc.) is available to the page.
// A tiny HTTP server on 127.0.0.1:8888 only receives the Spotify OAuth redirect:
// login happens in the user's normal browser (Google sign-in refuses embedded
// webviews), and the code is handed to the app through /auth/poll.
package main

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"sync"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend
var frontend embed.FS

const (
	appTitle    = "Lyrics for Spotify"
	callbackAdr = "127.0.0.1:8888"
)

var (
	appCtx context.Context
	authMu sync.Mutex
	auth   = map[string]string{}
	portOK bool
)

const donePage = `<!DOCTYPE html><html lang="zh-Hant"><head><meta charset="utf-8"><title>Lyrics for Spotify</title>
<style>body{margin:0;height:100vh;display:grid;place-items:center;background:#0b0b0e;color:#fff;font-family:"Noto Sans TC","Microsoft JhengHei",system-ui,sans-serif;text-align:center}
h1{font-size:28px}p{color:#ccc}footer{position:fixed;bottom:10px;left:0;right:0;font-size:12px;color:#aaa}a{color:#fff}</style></head>
<body><main><h1>%s</h1><p>%s</p></main>
<footer>prod by <a href="https://discord.com/users/305548074980343808" target="_blank" rel="noopener">老漢</a></footer></body></html>`

// callback server: receives Spotify's redirect in the user's browser.
func callbackMux() *http.ServeMux {
	m := http.NewServeMux()
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if q.Get("code") == "" && q.Get("error") == "" {
			w.Write([]byte(fmt.Sprintf(donePage, "Lyrics for Spotify", "這個網址是登入用的，請回到 Lyrics for Spotify 程式。")))
			return
		}
		authMu.Lock()
		auth = map[string]string{"code": q.Get("code"), "state": q.Get("state"), "error": q.Get("error")}
		authMu.Unlock()
		if appCtx != nil {
			runtime.WindowUnminimise(appCtx)
			runtime.WindowShow(appCtx)
		}
		if q.Get("error") != "" {
			w.Write([]byte(fmt.Sprintf(donePage, "登入已取消", "可以關閉這個分頁，回到 Lyrics for Spotify 再試一次。")))
			return
		}
		w.Write([]byte(fmt.Sprintf(donePage, "✅ 登入完成", "可以關閉這個分頁，回到 Lyrics for Spotify。")))
	})
	// used by the installer / uninstaller to close a running copy before replacing it
	m.HandleFunc("/quit", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", 405)
			return
		}
		w.WriteHeader(204)
		if appCtx != nil {
			go runtime.Quit(appCtx)
		}
	})
	return m
}

// app API: served through Wails' asset server (same origin as the page).
func apiMux() *http.ServeMux {
	m := http.NewServeMux()
	m.HandleFunc("/api/ne/search", neSearch)
	m.HandleFunc("/api/ne/lyric", neLyric)
	m.HandleFunc("/api/qq/search", qqSearch)
	m.HandleFunc("/api/cover", coverProxy)
	m.HandleFunc("/api/update", updateCheck)
	m.HandleFunc("/api/update/install", updateInstall)
	m.HandleFunc("/api/update/progress", updateProgress)
	m.HandleFunc("/api/qq/lyric", qqLyric)
	m.HandleFunc("/auth/poll", func(w http.ResponseWriter, r *http.Request) {
		authMu.Lock()
		out := auth
		auth = map[string]string{}
		authMu.Unlock()
		writeJSON(w, out)
	})
	m.HandleFunc("/auth/ready", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]bool{"ok": portOK})
	})
	return m
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--uninstall" {
		uninstall()
		return
	}
	if ln, err := net.Listen("tcp", callbackAdr); err == nil {
		portOK = true
		go http.Serve(ln, callbackMux())
	}

	assets, _ := fs.Sub(frontend, "frontend")
	err := wails.Run(&options.App{
		Title:            appTitle,
		Width:            1280,
		Height:           800,
		MinWidth:         300,
		MinHeight:        150,
		Frameless:        true,
		BackgroundColour: &options.RGBA{R: 0, G: 0, B: 0, A: 0},
		AssetServer:      &assetserver.Options{Assets: assets, Handler: apiMux()},
		OnStartup:        func(ctx context.Context) { appCtx = ctx },
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "lyrics-for-spotify-laohan",
			OnSecondInstanceLaunch: func(options.SecondInstanceData) {
				if appCtx != nil {
					runtime.WindowUnminimise(appCtx)
					runtime.WindowShow(appCtx)
				}
			},
		},
		Windows: &windows.Options{
			WebviewIsTransparent: true,
			WindowIsTranslucent:  true,
			BackdropType:         windows.None,
			DisablePinchZoom:     true,
			Theme:                windows.Dark,
		},
	})
	if err != nil {
		msgBox("啟動失敗：" + err.Error())
	}
}
