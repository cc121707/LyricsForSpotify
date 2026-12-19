package tw.laohan.lyrics;

import android.app.Activity;
import android.app.Dialog;
import android.app.UiModeManager;
import android.content.ActivityNotFoundException;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.content.res.Configuration;
import android.graphics.Color;
import android.net.Uri;
import android.os.Bundle;
import android.view.KeyEvent;
import android.view.View;
import android.view.WindowManager;
import android.webkit.JavascriptInterface;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceRequest;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.Toast;

import java.io.BufferedReader;
import java.io.File;
import java.io.InputStreamReader;

/** Full-screen WebView over the bundled Go backend (libserver.so on 127.0.0.1). */
public class MainActivity extends Activity {
    static final int PORT = 18899;
    static final String HOME = "http://127.0.0.1:" + PORT + "/";
    WebView web;
    Process server;
    Dialog login;
    Updater updater = new Updater(this);

    @Override
    protected void onCreate(Bundle b) {
        super.onCreate(b);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        web = new WebView(this);
        web.setBackgroundColor(Color.parseColor("#121212"));
        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setMediaPlaybackRequiresUserGesture(false);
        web.addJavascriptInterface(new Bridge(), "AndroidRT");
        web.setWebChromeClient(new WebChromeClient());
        web.setWebViewClient(new WebViewClient() {
            @Override
            public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) {
                String u = r.getUrl().toString();
                if (u.startsWith(HOME)) return false;
                openExternal(u);
                return true;
            }
        });
        setContentView(web);
        immersive();
        new Thread(this::startServer).start();
    }

    void startServer() {
        try {
            File exe = new File(getApplicationInfo().nativeLibraryDir, "libserver.so");
            server = new ProcessBuilder(exe.getPath(), String.valueOf(PORT)).redirectErrorStream(true).start();
            BufferedReader out = new BufferedReader(new InputStreamReader(server.getInputStream()));
            String line = out.readLine(); // "ready"; stdin stays open so the server exits with us
            runOnUiThread(() -> {
                if ("ready".equals(line)) { web.loadUrl(HOME); web.postDelayed(updater::check, 5000); }
                else web.loadData("<body style='background:#121212;color:#fff;font-family:sans-serif;padding:24px'>啟動失敗，請重新開啟程式。</body>", "text/html; charset=utf-8", "utf-8");
            });
        } catch (Exception e) {
            runOnUiThread(() -> Toast.makeText(this, "啟動失敗：" + e.getMessage(), Toast.LENGTH_LONG).show());
        }
    }

    boolean isTv() {
        UiModeManager m = (UiModeManager) getSystemService(UI_MODE_SERVICE);
        return (m != null && m.getCurrentModeType() == Configuration.UI_MODE_TYPE_TELEVISION)
                || getPackageManager().hasSystemFeature(PackageManager.FEATURE_LEANBACK);
    }

    void openExternal(String u) {
        try {
            startActivity(new Intent(Intent.ACTION_VIEW, Uri.parse(u)));
        } catch (ActivityNotFoundException e) {
            Toast.makeText(this, "這台裝置沒有瀏覽器可以開啟連結", Toast.LENGTH_LONG).show();
        }
    }

    /** Spotify login inside the app, so the backend keeps running; Spotify redirects to 127.0.0.1:8888. */
    void showLogin(String url) {
        if (login != null) login.dismiss();
        WebView w = new WebView(this);
        w.getSettings().setJavaScriptEnabled(true);
        w.getSettings().setDomStorageEnabled(true);
        w.setWebViewClient(new WebViewClient() {
            @Override
            public void onPageFinished(WebView v, String u) {
                if (u.startsWith("http://127.0.0.1:8888/") && login != null) {
                    v.postDelayed(() -> { if (login != null) { login.dismiss(); login = null; } }, 800);
                }
            }
        });
        login = new Dialog(this, android.R.style.Theme_Black_NoTitleBar_Fullscreen);
        login.setContentView(w);
        login.setOnDismissListener(d -> { w.destroy(); login = null; });
        login.show();
        w.loadUrl(url);
    }

    class Bridge {
        @JavascriptInterface public void open(String u) {
            runOnUiThread(() -> {
                if (u.startsWith("https://accounts.spotify.com/")) showLogin(u);
                else openExternal(u);
            });
        }
        @JavascriptInterface public void quit() { runOnUiThread(MainActivity.this::finish); }
        @JavascriptInterface public boolean isTv() { return MainActivity.this.isTv(); }
    }

    void js(String code) { web.evaluateJavascript(code, null); }

    @Override
    public boolean dispatchKeyEvent(KeyEvent e) {
        if (e.getAction() == KeyEvent.ACTION_DOWN) {
            switch (e.getKeyCode()) {
                case KeyEvent.KEYCODE_MEDIA_PLAY_PAUSE: js("document.getElementById('cPlay').click()"); return true;
                case KeyEvent.KEYCODE_MEDIA_NEXT: js("document.getElementById('cNext').click()"); return true;
                case KeyEvent.KEYCODE_MEDIA_PREVIOUS: js("document.getElementById('cPrev').click()"); return true;
                case KeyEvent.KEYCODE_MENU: js("document.getElementById('wMenu').click()"); return true;
            }
        }
        return super.dispatchKeyEvent(e);
    }

    @Override
    public void onBackPressed() {
        web.evaluateJavascript("window.androidBack&&androidBack()", r -> {
            if (!"true".equals(r)) MainActivity.super.onBackPressed();
        });
    }

    void immersive() {
        getWindow().getDecorView().setSystemUiVisibility(View.SYSTEM_UI_FLAG_LAYOUT_STABLE
                | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION
                | View.SYSTEM_UI_FLAG_FULLSCREEN | View.SYSTEM_UI_FLAG_HIDE_NAVIGATION
                | View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY);
    }

    @Override
    public void onWindowFocusChanged(boolean f) {
        super.onWindowFocusChanged(f);
        if (f) immersive();
    }

    @Override
    protected void onResume() {
        super.onResume();
        updater.onResume();
    }

    @Override
    protected void onDestroy() {
        if (server != null) server.destroy();
        web.destroy();
        super.onDestroy();
    }
}
