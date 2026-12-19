package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// appVersion is set from the git tag at build time (-ldflags "-X main.appVersion=5.3.2").
var appVersion = "5.3.1"

const updateRepo = "cc121707/LyricsForSpotify"

type release struct {
	Tag    string `json:"tag_name"`
	URL    string `json:"html_url"`
	Assets []struct {
		Name   string `json:"name"`
		URL    string `json:"browser_download_url"`
		Size   int64  `json:"size"`
		Digest string `json:"digest"` // "sha256:<hex>", computed by GitHub on upload
	} `json:"assets"`
}

// latestRelease asks GitHub for the newest published release. Sends nothing but the request itself.
func latestRelease() (*release, error) {
	req, _ := http.NewRequest("GET", "https://api.github.com/repos/"+updateRepo+"/releases/latest", nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "LyricsForSpotify/"+appVersion)
	resp, err := hc.Do(req)
	if err != nil {
		return nil, errors.New("連不到 GitHub")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, errors.New("GitHub 回應 " + strconv.Itoa(resp.StatusCode))
	}
	var rel release
	if json.NewDecoder(resp.Body).Decode(&rel) != nil {
		return nil, errors.New("GitHub 回應看不懂")
	}
	return &rel, nil
}

// setupAsset returns the installer zip of a release (URL, size, sha256 hex), only if it lives on github.com
// and GitHub gave a valid sha256 digest for it.
func setupAsset(rel *release) (string, int64, string) {
	for _, a := range rel.Assets {
		u, err := url.Parse(a.URL)
		if err == nil && u.Scheme == "https" && u.Host == "github.com" &&
			strings.HasPrefix(u.Path, "/"+updateRepo+"/releases/download/") && strings.HasSuffix(a.Name, "-Setup.zip") {
			if sum := sha256Hex(a.Digest); sum != "" {
				return a.URL, a.Size, sum
			}
		}
	}
	return "", 0, ""
}

// sha256Hex returns the lowercase hex of a "sha256:<64 hex>" digest, or "" if it isn't one.
func sha256Hex(d string) string {
	h, ok := strings.CutPrefix(d, "sha256:")
	if b, err := hex.DecodeString(h); !ok || err != nil || len(b) != sha256.Size {
		return ""
	}
	return strings.ToLower(h)
}

// /api/update
func updateCheck(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"current": appVersion}
	rel, err := latestRelease()
	if err != nil {
		out["error"] = err.Error()
		writeJSON(w, out)
		return
	}
	latest := strings.TrimLeft(rel.Tag, "vV")
	page := rel.URL
	if !strings.HasPrefix(page, "https://github.com/") {
		page = "https://github.com/" + updateRepo + "/releases/latest"
	}
	asset, _, _ := setupAsset(rel)
	out["latest"], out["url"], out["newer"], out["auto"] = latest, page, newer(latest, appVersion), asset != ""
	writeJSON(w, out)
}

// ---- one-click update: download the installer zip, unpack, run it, quit ----

var upd struct {
	sync.Mutex
	Phase string `json:"phase"` // idle, download, unpack, launch, error
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
	Err   string `json:"error,omitempty"`
}

func setPhase(p, e string) { upd.Lock(); upd.Phase, upd.Err = p, e; upd.Unlock() }

type countW struct{}

func (countW) Write(b []byte) (int, error) {
	upd.Lock()
	upd.Done += int64(len(b))
	upd.Unlock()
	return len(b), nil
}

// POST /api/update/install starts the download; GET /api/update/progress reports it.
func updateInstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "POST only", 405)
		return
	}
	upd.Lock()
	busy := upd.Phase == "download" || upd.Phase == "unpack" || upd.Phase == "launch"
	if !busy {
		upd.Phase, upd.Done, upd.Total, upd.Err = "download", 0, 0, ""
	}
	upd.Unlock()
	if !busy {
		go func() {
			if err := doUpdate(); err != nil {
				setPhase("error", err.Error())
			}
		}()
	}
	updateProgress(w, r)
}

func updateProgress(w http.ResponseWriter, r *http.Request) {
	upd.Lock()
	defer upd.Unlock()
	writeJSON(w, map[string]any{"phase": upd.Phase, "done": upd.Done, "total": upd.Total, "error": upd.Err})
}

func doUpdate() error {
	rel, err := latestRelease() // re-ask GitHub; never trust a URL from the page
	if err != nil {
		return err
	}
	if !newer(strings.TrimLeft(rel.Tag, "vV"), appVersion) {
		return errors.New("已經是最新版本")
	}
	src, size, want := setupAsset(rel)
	if src == "" {
		return errors.New("這一版沒有安裝檔，請到下載頁手動下載")
	}
	const maxSize = 200 << 20
	if size > maxSize {
		return errors.New("安裝檔大小不對")
	}
	upd.Lock()
	upd.Total = size
	upd.Unlock()

	dir := filepath.Join(os.TempDir(), "LyricsForSpotify-update")
	os.RemoveAll(dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return errors.New("無法建立暫存資料夾")
	}
	zipPath := filepath.Join(dir, "setup.zip")
	dl := &http.Client{} // no 8 s timeout: the zip is several MB
	req, _ := http.NewRequest("GET", src, nil)
	req.Header.Set("User-Agent", "LyricsForSpotify/"+appVersion)
	resp, err := dl.Do(req)
	if err != nil {
		return errors.New("下載失敗，請檢查網路")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return errors.New("下載失敗（" + strconv.Itoa(resp.StatusCode) + "）")
	}
	f, err := os.Create(zipPath)
	if err != nil {
		return errors.New("無法寫入暫存檔")
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h, countW{}), io.LimitReader(resp.Body, maxSize+1))
	f.Close()
	if err != nil || n > maxSize || (size > 0 && n != size) {
		return errors.New("下載不完整，請再試一次")
	}
	if hex.EncodeToString(h.Sum(nil)) != want {
		os.Remove(zipPath)
		return errors.New("安裝檔驗證失敗（SHA256 對不上），請到下載頁手動下載")
	}

	setPhase("unpack", "")
	exe := filepath.Join(dir, "LyricsForSpotify-Setup.exe")
	if err := unzipOne(zipPath, "LyricsForSpotify-Setup.exe", exe); err != nil {
		return err
	}

	setPhase("launch", "")
	if err := exec.Command(exe).Start(); err != nil {
		return errors.New("無法啟動安裝程式")
	}
	if appCtx != nil {
		go runtime.Quit(appCtx) // the installer replaces our exe, so get out of its way
	}
	return nil
}

func unzipOne(zipPath, name, dst string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return errors.New("安裝檔壞掉了，請再試一次")
	}
	defer zr.Close()
	for _, zf := range zr.File {
		if zf.Name != name {
			continue
		}
		in, err := zf.Open()
		if err != nil {
			return errors.New("安裝檔壞掉了，請再試一次")
		}
		defer in.Close()
		out, err := os.Create(dst)
		if err != nil {
			return errors.New("無法寫入暫存檔")
		}
		_, err = io.Copy(out, io.LimitReader(in, 200<<20))
		out.Close()
		if err != nil {
			return errors.New("解壓縮失敗")
		}
		return nil
	}
	return errors.New("壓縮檔裡找不到安裝程式")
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
