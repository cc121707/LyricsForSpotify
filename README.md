# Lyrics for Spotify

Spotify 內建的歌詞不太好看，有些歌也沒有，所以做了這個 Windows 版的同步歌詞程式。可以全螢幕沉浸著看，也能縮成小視窗、開透明背景掛在桌面角落；背景可以是專輯封面、跟著封面顏色流動，或直接放 MV。

![封面背景](docs/screens/1-cover.jpg)

| 流動背景 | 半圓模式 |
|---|---|
| ![流動背景](docs/screens/2-fluid.jpg) | ![半圓模式](docs/screens/3-arc.jpg) |

![小視窗＋透明背景](docs/screens/4-mini-transparent.jpg)

畫面裡的歌名、封面和歌詞都是示範用的。

## 下載

到 [Releases](https://github.com/cc121707/LyricsForSpotify/releases/latest) 下載最新的 `LyricsForSpotify-vX.Y.Z-Setup.zip`，解壓後執行 `LyricsForSpotify-Setup.exe`，照安裝精靈一步一步按就好。

- 需要 Spotify Premium。第一次使用要照程式裡的教學，建立一個自己的 Spotify 開發者 App。
- 程式沒有數位簽章，Windows 可能會跳出「Windows 已保護您的電腦」，按「其他資訊 → 仍要執行」就可以。
- 安裝時會先顯示使用條款與隱私聲明。你的資料只存在自己的電腦，作者不會收集任何資料。
- 裝好之後，有新版會在程式裡提醒你；v5.4.1 起按「立即更新」就能自動更新。

每一版改了什麼，可以看 [更新紀錄](CHANGELOG.md)。

## 發布新版（維護者）

把 `VERSION` 改成新版本號（例如 `5.3.2`）並推上 main，GitHub Actions 會自動建置安裝檔並發布 Release `v5.3.2`；已安裝的程式開啟時會提示更新。也可以在 Actions → Publish 手動執行，或推 `v5.3.2` 標籤。
本機建置：`scripts/build.sh 5.3.2`（需要 Go 與 llvm）。

---

prod by [老漢](https://discord.com/users/305548074980343808)　·　喜歡的話可以 [贊助我](https://portaly.cc/manman49)
