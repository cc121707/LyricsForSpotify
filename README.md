# Lyrics for Spotify

Windows 上的 Spotify 同步歌詞程式：沉浸式全螢幕、小視窗、透明背景、專輯封面流動背景、MV 切換。

![封面背景](docs/screens/1-cover.jpg)

| 流動背景 | 半圓模式 |
|---|---|
| ![流動背景](docs/screens/2-fluid.jpg) | ![半圓模式](docs/screens/3-arc.jpg) |

![小視窗＋透明背景](docs/screens/4-mini-transparent.jpg)

畫面中的歌曲、封面與歌詞皆為示範內容。

## 下載

到 [Releases](https://github.com/cc121707/LyricsForSpotify/releases/latest) 下載最新的 `LyricsForSpotify-vX.Y.Z-Setup.zip`，解壓後執行 `LyricsForSpotify-Setup.exe`。

程式沒有數位簽章，Windows 可能會顯示「Windows 已保護您的電腦」，按「其他資訊 → 仍要執行」即可。

各版本更新內容見 [CHANGELOG.md](CHANGELOG.md)。

使用前請閱讀 `使用條款與隱私聲明.txt`：所有資料只存在你的電腦，作者不收集任何資料。

## 發布新版（維護者）

把 `VERSION` 改成新版本號（例如 `5.3.2`）並推上 main，GitHub Actions 會自動建置安裝檔並發布 Release `v5.3.2`；已安裝的程式開啟時會提示更新。也可以在 Actions → Publish 手動執行，或推 `v5.3.2` 標籤。
本機建置：`scripts/build.sh 5.3.2`（需要 Go 與 llvm）。

---

prod by [老漢](https://discord.com/users/305548074980343808)
