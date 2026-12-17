//go:build windows

package main

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"
)

func msgBox(text string) { msgBoxFlags(text, 0x40) }

func msgBoxFlags(text string, flags uintptr) int {
	t, _ := syscall.UTF16PtrFromString(text)
	c, _ := syscall.UTF16PtrFromString(appTitle)
	r, _, _ := syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), flags)
	return int(r)
}

func hidden(cmd *exec.Cmd) *exec.Cmd {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return cmd
}

// uninstall is run by Windows' "Apps" settings (UninstallString = exe --uninstall).
func uninstall() {
	if msgBoxFlags("要移除 Lyrics for Spotify 嗎？", 0x24) != 6 { // MB_YESNO|MB_ICONQUESTION → IDYES
		return
	}
	c := &http.Client{Timeout: 2 * time.Second}
	if r, err := c.Post("http://"+callbackAdr+"/quit", "text/plain", nil); err == nil {
		r.Body.Close()
		time.Sleep(time.Second)
	}
	home, _ := os.UserHomeDir()
	os.Remove(filepath.Join(home, "Desktop", appTitle+".lnk"))
	os.Remove(filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs`, appTitle+".lnk"))
	hidden(exec.Command("reg", "delete", `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\LyricsForSpotify`, "/f")).Run()
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		// only our own files: the user may have picked a folder that also holds other things
		os.Remove(filepath.Join(dir, "使用條款與隱私聲明.txt"))
		hidden(exec.Command("cmd", "/c", "ping 127.0.0.1 -n 3 >nul & del /f /q \""+exe+"\" & rmdir \""+dir+"\"")).Start()
	}
	msgBox("已移除 Lyrics for Spotify。\n（WebView2 的登入資料在 %APPDATA%\\LyricsForSpotify.exe，想清乾淨可以一併刪除）")
}
