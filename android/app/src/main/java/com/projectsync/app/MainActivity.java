package com.projectsync.app;

import android.app.Activity;
import android.app.DownloadManager;
import android.content.ActivityNotFoundException;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.graphics.Insets;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.view.View;
import android.view.WindowInsets;
import android.widget.Toast;
import android.webkit.CookieManager;
import android.webkit.JavascriptInterface;
import android.webkit.URLUtil;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.window.OnBackInvokedDispatcher;

import org.json.JSONObject;

/**
 * PROJECT SYNC for Android: the customer website (/app) in a WebView, so the
 * app and the site share one design, one account and one API. Changes made
 * on either show up on the other at once through the server's live event
 * stream. The server address is asked on first start and can be changed from
 * the app (Account) later.
 *
 * Sign-in pages of cloud providers open in the phone's browser: Google and
 * others refuse embedded sign-in, and the new connection reaches the app
 * through the live updates when the browser returns to the server.
 */
public class MainActivity extends Activity {
    private static final String PREFS = "projectsync";
    private static final String KEY_SERVER = "server";
    private static final String SETUP = "file:///android_asset/setup.html";
    private static final int FILE_REQUEST = 1;

    private WebView web;
    private String server; // e.g. "http://192.168.1.20:8080", "" = not set
    private ValueCallback<Uri[]> fileCallback;

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        web = new WebView(this);
        setContentView(web);
        // Keep the page clear of the status and navigation bars (edge to edge).
        web.setOnApplyWindowInsetsListener((v, insets) -> {
            if (Build.VERSION.SDK_INT >= 30) {
                Insets i = insets.getInsets(WindowInsets.Type.systemBars() | WindowInsets.Type.ime());
                v.setPadding(i.left, i.top, i.right, i.bottom);
            } else {
                v.setPadding(insets.getSystemWindowInsetLeft(), insets.getSystemWindowInsetTop(),
                        insets.getSystemWindowInsetRight(), insets.getSystemWindowInsetBottom());
            }
            return insets;
        });

        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setAllowFileAccess(false);
        s.setUserAgentString(s.getUserAgentString() + " ProjectSyncApp/" + BuildConfigVersion.name(this));
        CookieManager.getInstance().setAcceptCookie(true);

        web.addJavascriptInterface(new Bridge(), "PSApp");
        web.setWebViewClient(new Client());
        web.setWebChromeClient(new Chrome());
        web.setDownloadListener(this::download);

        if (Build.VERSION.SDK_INT >= 33) {
            getOnBackInvokedDispatcher().registerOnBackInvokedCallback(
                    OnBackInvokedDispatcher.PRIORITY_DEFAULT, this::back);
        }

        server = prefs().getString(KEY_SERVER, "");
        if (state != null) {
            web.restoreState(state);
        } else if (server.isEmpty()) {
            web.loadUrl(SETUP);
        } else {
            web.loadUrl(server + "/app");
        }
    }

    private SharedPreferences prefs() {
        return getSharedPreferences(PREFS, Context.MODE_PRIVATE);
    }

    private void back() {
        if (web.canGoBack()) web.goBack();
        else moveTaskToBack(true);
    }

    @Override
    @SuppressWarnings("deprecation")
    public void onBackPressed() {
        back();
    }

    @Override
    protected void onSaveInstanceState(Bundle out) {
        super.onSaveInstanceState(out);
        web.saveState(out);
    }

    @Override
    protected void onPause() {
        super.onPause();
        CookieManager.getInstance().flush(); // stay signed in
    }

    /** File downloads from the server go to Downloads, with the session cookie. */
    private void download(String url, String ua, String disposition, String mime, long length) {
        Uri u = Uri.parse(url);
        if (!ours(u)) return;
        String name = URLUtil.guessFileName(url, disposition, mime);
        DownloadManager.Request req = new DownloadManager.Request(u)
                .addRequestHeader("Cookie", CookieManager.getInstance().getCookie(url))
                .addRequestHeader("User-Agent", ua)
                .setMimeType(mime)
                .setTitle(name)
                .setNotificationVisibility(DownloadManager.Request.VISIBILITY_VISIBLE_NOTIFY_COMPLETED)
                .setDestinationInExternalPublicDir(android.os.Environment.DIRECTORY_DOWNLOADS, name);
        DownloadManager dm = (DownloadManager) getSystemService(Context.DOWNLOAD_SERVICE);
        if (dm != null) {
            dm.enqueue(req);
            Toast.makeText(this, name + " downloading", Toast.LENGTH_SHORT).show();
        }
    }

    /** True when url is on the configured server (or the bundled setup page). */
    private boolean ours(Uri url) {
        if (url == null) return false;
        if (url.toString().startsWith("file:///android_asset/")) return true;
        if (server.isEmpty()) return false;
        Uri s = Uri.parse(server);
        return s.getScheme() != null && s.getScheme().equals(url.getScheme())
                && s.getHost() != null && s.getHost().equalsIgnoreCase(url.getHost())
                && s.getPort() == url.getPort();
    }

    private void showSetup(String error) {
        String q = error == null ? "" : "?error=" + Uri.encode(error) + "&server=" + Uri.encode(server);
        web.loadUrl(SETUP + q);
    }

    private class Client extends WebViewClient {
        @Override
        public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest req) {
            Uri url = req.getUrl();
            if (ours(url)) return false;
            try { // cloud sign-in pages and other sites: the phone's browser
                startActivity(new Intent(Intent.ACTION_VIEW, url));
            } catch (ActivityNotFoundException ignored) {
            }
            return true;
        }

        @Override
        public void onReceivedError(WebView view, WebResourceRequest req, WebResourceError err) {
            if (req.isForMainFrame() && !req.getUrl().toString().startsWith("file:")) {
                showSetup("Could not reach the server (" + err.getDescription() + ")");
            }
        }
    }

    private class Chrome extends WebChromeClient {
        // <input type="file">: uploads from the phone.
        @Override
        public boolean onShowFileChooser(WebView view, ValueCallback<Uri[]> cb, FileChooserParams params) {
            if (fileCallback != null) fileCallback.onReceiveValue(null);
            fileCallback = cb;
            try {
                startActivityForResult(params.createIntent(), FILE_REQUEST);
            } catch (ActivityNotFoundException e) {
                fileCallback = null;
                return false;
            }
            return true;
        }
    }

    @Override
    protected void onActivityResult(int request, int result, Intent data) {
        super.onActivityResult(request, result, data);
        if (request != FILE_REQUEST || fileCallback == null) return;
        Uri[] picked = WebChromeClient.FileChooserParams.parseResult(result, data);
        if (picked == null && data != null && data.getClipData() != null) {
            picked = new Uri[data.getClipData().getItemCount()];
            for (int i = 0; i < picked.length; i++) picked[i] = data.getClipData().getItemAt(i).getUri();
        }
        fileCallback.onReceiveValue(picked);
        fileCallback = null;
    }

    /** window.PSApp: used by the setup page and the app's account screen. */
    private class Bridge {
        @JavascriptInterface
        public String info() {
            try {
                return new JSONObject().put("server", server).put("version", BuildConfigVersion.name(MainActivity.this)).toString();
            } catch (Exception e) {
                return "{}";
            }
        }

        /** Saves the server address and opens the app there. */
        @JavascriptInterface
        public void setServer(String url) {
            String u = url == null ? "" : url.trim();
            while (u.endsWith("/")) u = u.substring(0, u.length() - 1);
            if (!u.isEmpty() && !u.startsWith("http://") && !u.startsWith("https://")) u = "http://" + u;
            final String next = u;
            runOnUiThread(() -> {
                if (!ours(Uri.parse(web.getUrl() == null ? "" : web.getUrl()))) return;
                server = next;
                prefs().edit().putString(KEY_SERVER, next).apply();
                if (next.isEmpty()) web.loadUrl(SETUP);
                else web.loadUrl(next + "/app");
            });
        }

        /** Opens the setup page to change the server address. */
        @JavascriptInterface
        public void changeServer() {
            runOnUiThread(() -> {
                if (ours(Uri.parse(web.getUrl() == null ? "" : web.getUrl()))) showSetup(null);
            });
        }
    }
}
