// LyricsForSpotify-Setup.exe — installer wizard (Wails + WebView2).
// Steps: terms (must agree) → install folder (user can choose) → options → install → finish.
// Per-user install, no admin rights needed unless the user picks a protected folder.
package main

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed LyricsForSpotify.exe
var appExe []byte

//go:embed terms.txt
var terms string

//go:embed all:frontend
var ui embed.FS

// version is set from the git tag at build time (-ldflags "-X main.version=5.3.2").
var version = "5.3.1"

const (
	appName = "Lyrics for Spotify"
	exeName = "LyricsForSpotify.exe"
	regKey  = `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\LyricsForSpotify`
)

// Installer is bound to the page as window.go.main.Installer.*
type Installer struct{ ctx context.Context }

func hidden(cmd *exec.Cmd) *exec.Cmd {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return cmd
}

func regGet(name string) string {
	out, err := hidden(exec.Command("reg", "query", regKey, "/v", name)).Output()
	if err != nil {
		return ""
	}
	for _, ln := range strings.Split(string(out), "\n") {
		if i := strings.Index(ln, "REG_SZ"); i >= 0 {
			return strings.TrimSpace(ln[i+len("REG_SZ"):])
		}
	}
	return ""
}

func (a *Installer) Info() map[string]string {
	return map[string]string{"version": version, "terms": terms, "size": "約 12 MB"}
}

// DefaultDir: previous install location (upgrade) or %LOCALAPPDATA%\Programs\LyricsForSpotify
func (a *Installer) DefaultDir() string {
	if d := regGet("InstallLocation"); d != "" {
		return d
	}
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "LyricsForSpotify")
}

// PickDir opens a folder dialog; the app always gets its own "LyricsForSpotify" subfolder.
func (a *Installer) PickDir(current string) string {
	start := current
	for start != "" {
		if st, err := os.Stat(start); err == nil && st.IsDir() {
			break
		}
		start = filepath.Dir(start)
		if start == filepath.Dir(start) {
			break
		}
	}
	d, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "選擇安裝位置", DefaultDirectory: start})
	if err != nil || d == "" {
		return current
	}
	if !strings.EqualFold(filepath.Base(d), "LyricsForSpotify") {
		d = filepath.Join(d, "LyricsForSpotify")
	}
	return d
}

func shortcut(lnk, target, dir string) error {
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	ps := "$s=(New-Object -ComObject WScript.Shell).CreateShortcut(" + q(lnk) + ");" +
		"$s.TargetPath=" + q(target) + ";$s.WorkingDirectory=" + q(dir) + ";" +
		"$s.IconLocation=" + q(target+",0") + ";$s.Description=" + q("Spotify 同步歌詞") + ";$s.Save()"
	return hidden(exec.Command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", ps)).Run()
}

func regSet(name, typ, val string) {
	hidden(exec.Command("reg", "add", regKey, "/v", name, "/t", typ, "/d", val, "/f")).Run()
}

// Install returns "" on success, otherwise a message for the user.
func (a *Installer) Install(dir string, desktop, startMenu bool) string {
	dir = filepath.Clean(strings.TrimSpace(dir))
	if dir == "" || dir == "." || !filepath.IsAbs(dir) {
		return "安裝位置無效，請選擇一個資料夾。"
	}
	// close a running copy so its exe can be replaced
	c := &http.Client{Timeout: 2 * time.Second}
	if r, err := c.Post("http://127.0.0.1:8888/quit", "text/plain", nil); err == nil {
		r.Body.Close()
		time.Sleep(time.Second)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return explain(err, dir)
	}
	exe := filepath.Join(dir, exeName)
	var err error
	for i := 0; i < 5; i++ {
		if err = os.WriteFile(exe, appExe, 0o755); err == nil {
			break
		}
		time.Sleep(time.Second)
	}
	if err != nil {
		return explain(err, dir)
	}
	os.WriteFile(filepath.Join(dir, "使用條款與隱私聲明.txt"), []byte(strings.ReplaceAll(terms, "\n", "\r\n")), 0o644)

	home, _ := os.UserHomeDir()
	deskLnk := filepath.Join(home, "Desktop", appName+".lnk")
	startLnk := filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs`, appName+".lnk")
	if desktop {
		shortcut(deskLnk, exe, dir)
	} else {
		os.Remove(deskLnk)
	}
	if startMenu {
		shortcut(startLnk, exe, dir)
	} else {
		os.Remove(startLnk)
	}
	regSet("DisplayName", "REG_SZ", appName)
	regSet("DisplayVersion", "REG_SZ", version)
	regSet("Publisher", "REG_SZ", "老漢")
	regSet("DisplayIcon", "REG_SZ", exe)
	regSet("InstallLocation", "REG_SZ", dir)
	regSet("UninstallString", "REG_SZ", `"`+exe+`" --uninstall`)
	regSet("URLInfoAbout", "REG_SZ", "https://discord.com/users/305548074980343808")
	regSet("NoModify", "REG_DWORD", "1")
	regSet("NoRepair", "REG_DWORD", "1")
	regSet("EstimatedSize", "REG_DWORD", "12000")
	return ""
}

func explain(err error, dir string) string {
	if errors.Is(err, fs.ErrPermission) {
		return "沒有權限寫入「" + dir + "」。\n請換一個位置（例如預設位置），或在安裝程式上按右鍵「以系統管理員身分執行」。"
	}
	return "安裝失敗：" + err.Error() + "\n如果程式正在執行，請先關閉它再試一次。"
}

func (a *Installer) Launch(dir string) { exec.Command(filepath.Join(dir, exeName)).Start() }
func (a *Installer) Quit()             { runtime.Quit(a.ctx) }

func main() {
	inst := &Installer{}
	assets, _ := fs.Sub(ui, "frontend")
	err := wails.Run(&options.App{
		Title:            appName + " 安裝程式",
		Width:            720,
		Height:           560,
		DisableResize:    true,
		BackgroundColour: &options.RGBA{R: 18, G: 18, B: 18, A: 255},
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup:        func(ctx context.Context) { inst.ctx = ctx },
		Bind:             []interface{}{inst},
		Windows:          &windows.Options{Theme: windows.Dark},
	})
	if err != nil {
		println(err.Error())
	}
}
