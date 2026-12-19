package tw.laohan.lyrics;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.Intent;
import android.net.Uri;
import android.os.Build;
import android.provider.Settings;
import android.widget.Toast;

import androidx.core.content.FileProvider;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.File;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.util.Scanner;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * Checks GitHub for a newer APK (asset LyricsForSpotify-vX.Y.Z-bN.apk, N = build number),
 * downloads it and hands it to the system installer. Same signing key → installs over this one.
 */
class Updater {
    static final String REPO = "cc121707/LyricsForSpotify";
    static final String[] TAGS = {"android", "android-test"};   // stable channel first, then test
    static final Pattern NAME = Pattern.compile("LyricsForSpotify-v([0-9.]+)-b(\\d+)\\.apk");
    final Activity a;
    String url, name;
    long size;

    Updater(Activity a) { this.a = a; }

    void check() {
        new Thread(() -> {
            try {
                int mine = (int) (a.getPackageManager().getPackageInfo(a.getPackageName(), 0).versionCode - 100000L);
                int best = mine;
                for (String tag : TAGS) {
                    JSONObject rel = get("https://api.github.com/repos/" + REPO + "/releases/tags/" + tag);
                    if (rel == null) continue;
                    JSONArray as = rel.getJSONArray("assets");
                    for (int i = 0; i < as.length(); i++) {
                        JSONObject x = as.getJSONObject(i);
                        Matcher m = NAME.matcher(x.getString("name"));
                        String u = x.getString("browser_download_url");
                        if (m.matches() && Integer.parseInt(m.group(2)) > best
                                && u.startsWith("https://github.com/" + REPO + "/releases/download/")) {
                            best = Integer.parseInt(m.group(2));
                            url = u; size = x.getLong("size"); name = "v" + m.group(1) + "（" + best + "）";
                        }
                    }
                    if (url != null) break;
                }
                if (url != null) a.runOnUiThread(this::ask);
            } catch (Exception ignored) { }
        }).start();
    }

    void ask() {
        new AlertDialog.Builder(a)
                .setTitle("有新版本 " + name)
                .setMessage("要現在下載並更新嗎？更新完會重新開啟。")
                .setPositiveButton("立即更新", (d, w) -> download())
                .setNegativeButton("稍後", null)
                .show();
    }

    void download() {
        if (Build.VERSION.SDK_INT >= 26 && !a.getPackageManager().canRequestPackageInstalls()) {
            Toast.makeText(a, "請允許「安裝不明應用程式」，回來後會自動繼續更新", Toast.LENGTH_LONG).show();
            a.startActivity(new Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:" + a.getPackageName())));
            resumePending = true;
            return;
        }
        Toast.makeText(a, "下載新版中…", Toast.LENGTH_SHORT).show();
        new Thread(() -> {
            try {
                File dir = new File(a.getCacheDir(), "update");
                dir.mkdirs();
                File apk = new File(dir, "update.apk");
                HttpURLConnection c = (HttpURLConnection) new URL(url).openConnection();
                c.setInstanceFollowRedirects(true);
                long n = 0;
                try (InputStream in = c.getInputStream(); FileOutputStream out = new FileOutputStream(apk)) {
                    byte[] b = new byte[65536];
                    for (int r; (r = in.read(b)) > 0; ) { out.write(b, 0, r); n += r; }
                }
                if (n != size) throw new Exception("size");
                a.runOnUiThread(() -> install(apk));
            } catch (Exception e) {
                a.runOnUiThread(() -> Toast.makeText(a, "下載失敗，請稍後再試", Toast.LENGTH_LONG).show());
            }
        }).start();
    }

    boolean resumePending;

    void onResume() {
        if (resumePending && (Build.VERSION.SDK_INT < 26 || a.getPackageManager().canRequestPackageInstalls())) {
            resumePending = false;
            download();
        }
    }

    void install(File apk) {
        Uri u = FileProvider.getUriForFile(a, "tw.laohan.lyrics.files", apk);
        a.startActivity(new Intent(Intent.ACTION_VIEW).setDataAndType(u, "application/vnd.android.package-archive")
                .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_ACTIVITY_NEW_TASK));
    }

    static JSONObject get(String u) {
        try {
            HttpURLConnection c = (HttpURLConnection) new URL(u).openConnection();
            c.setRequestProperty("Accept", "application/vnd.github+json");
            c.setRequestProperty("User-Agent", "LyricsForSpotify-Android");
            c.setConnectTimeout(8000); c.setReadTimeout(8000);
            if (c.getResponseCode() != 200) return null;
            try (Scanner s = new Scanner(c.getInputStream(), "UTF-8").useDelimiter("\\A")) { return new JSONObject(s.next()); }
        } catch (Exception e) { return null; }
    }
}
