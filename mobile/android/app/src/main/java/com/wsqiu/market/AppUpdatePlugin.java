package com.wsqiu.market;

import android.content.Intent;
import android.net.Uri;
import android.os.Build;
import android.provider.Settings;

import androidx.core.content.FileProvider;

import com.getcapacitor.JSObject;
import com.getcapacitor.Plugin;
import com.getcapacitor.PluginCall;
import com.getcapacitor.PluginMethod;
import com.getcapacitor.annotation.CapacitorPlugin;

import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.security.MessageDigest;
import java.util.Locale;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/**
 * The native half of the self-hosted update flow. The remotely-served frontend
 * decides *whether* to update (it can be iterated without shipping an APK); this
 * plugin only downloads the new APK and hands it to the system installer.
 *
 * Tampering is not this plugin's problem to solve: Android refuses to install
 * over an existing app unless the signatures match. The sha256 check exists to
 * catch truncated or corrupted downloads before the system installer does, with
 * a message the user can act on.
 */
@CapacitorPlugin(name = "AppUpdate")
public class AppUpdatePlugin extends Plugin {

    private final ExecutorService executor = Executors.newSingleThreadExecutor();

    @PluginMethod
    public void downloadAndInstall(PluginCall call) {
        String url = call.getString("url");
        String sha256 = call.getString("sha256");
        if (url == null || sha256 == null || !sha256.matches("(?i)[0-9a-f]{64}")
                || !(url.startsWith("http://") || url.startsWith("https://"))) {
            call.reject("参数不合法");
            return;
        }

        // Android 8+ gates sideloading per app. Without the grant the install
        // intent silently shows nothing useful, so send the user straight to the
        // system toggle for this app and let the frontend say "授权后重试".
        if (!getContext().getPackageManager().canRequestPackageInstalls()) {
            Intent grant = new Intent(
                    Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                    Uri.parse("package:" + getContext().getPackageName()));
            grant.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
            getContext().startActivity(grant);
            call.reject("请先允许安装未知应用，授权后回来重试");
            return;
        }

        executor.execute(() -> {
            File apk = new File(getContext().getCacheDir(), "update.apk");
            try {
                download(url, apk);
                String actual = sha256Of(apk);
                if (!actual.equalsIgnoreCase(sha256)) {
                    throw new IOException("安装包校验失败，请重试");
                }
                Uri uri = FileProvider.getUriForFile(
                        getContext(), getContext().getPackageName() + ".fileprovider", apk);
                Intent install = new Intent(Intent.ACTION_VIEW);
                install.setDataAndType(uri, "application/vnd.android.package-archive");
                install.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_GRANT_READ_URI_PERMISSION);
                getContext().startActivity(install);
                call.resolve();
            } catch (Exception e) {
                //noinspection ResultOfMethodCallIgnored
                apk.delete();
                String reason = e.getMessage() != null ? e.getMessage() : e.getClass().getSimpleName();
                call.reject("下载失败：" + reason);
            }
        });
    }

    private void download(String url, File dest) throws IOException {
        HttpURLConnection conn = (HttpURLConnection) new URL(url).openConnection();
        conn.setConnectTimeout(15_000);
        conn.setReadTimeout(30_000);
        try {
            if (conn.getResponseCode() != HttpURLConnection.HTTP_OK) {
                throw new IOException("HTTP " + conn.getResponseCode());
            }
            long total = conn.getContentLengthLong();
            try (InputStream in = conn.getInputStream();
                 FileOutputStream out = new FileOutputStream(dest)) {
                byte[] buf = new byte[64 * 1024];
                long done = 0;
                int lastPercent = -1;
                int n;
                while ((n = in.read(buf)) != -1) {
                    out.write(buf, 0, n);
                    done += n;
                    // One event per whole percent, not per chunk: the bridge
                    // serialises every event through the WebView.
                    if (total > 0) {
                        int percent = (int) (done * 100 / total);
                        if (percent != lastPercent) {
                            lastPercent = percent;
                            JSObject ev = new JSObject();
                            ev.put("percent", percent);
                            notifyListeners("downloadProgress", ev);
                        }
                    }
                }
            }
        } finally {
            conn.disconnect();
        }
    }

    private String sha256Of(File file) throws Exception {
        MessageDigest md = MessageDigest.getInstance("SHA-256");
        try (InputStream in = new FileInputStream(file)) {
            byte[] buf = new byte[64 * 1024];
            int n;
            while ((n = in.read(buf)) != -1) {
                md.update(buf, 0, n);
            }
        }
        StringBuilder hex = new StringBuilder();
        for (byte b : md.digest()) {
            hex.append(String.format(Locale.ROOT, "%02x", b));
        }
        return hex.toString();
    }
}
