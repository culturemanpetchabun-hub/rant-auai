package io.github.culturemanpetchabun.mtteacher;

// AUAI MTTeacher แบบ WebView
// - ตัวแอป (index.html และไอคอน) ฝังอยู่ใน assets/web ของไฟล์ APK ใช้ได้แม้ไม่มีอินเทอร์เน็ต
// - เปิดผ่านที่อยู่ https://appassets.androidplatform.net/ (ส่งไฟล์จาก assets เอง) เพื่อให้เก็บเพลงในเครื่อง (localStorage) ได้ตามปกติ
// - จอไม่ดับระหว่างใช้ · ซ่อนแถบระบบ (ปัดขอบจอเพื่อเรียกกลับ) · หมุนจอได้ไม่โหลดใหม่
// - ส่งออกเพลงเป็นไฟล์ -> บันทึกลงโฟลเดอร์ Download · นำเข้าไฟล์ -> เลือกไฟล์จากเครื่อง
// - ลิงก์ออกนอกแอป (เช่น Google) เปิดด้วยเบราว์เซอร์ของเครื่อง

import android.app.Activity;
import android.content.ContentValues;
import android.content.Intent;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Environment;
import android.provider.MediaStore;
import android.view.View;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.view.WindowManager;
import android.webkit.JavascriptInterface;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.Toast;

import java.io.File;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;

public class MainActivity extends Activity {
    static final String HOST = "appassets.androidplatform.net";
    static final String START = "https://" + HOST + "/index.html";
    static final int PICK_FILE = 7;

    WebView web;
    ValueCallback<Uri[]> fileCallback;
    boolean gone;
    static String why = ""; // เหตุที่หน้าแอปปิดไปเอง ส่งให้หน้าเว็บจดไว้
    long lastBack;

    @Override
    protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        web = new WebView(this);
        web.setBackgroundColor(0xFF071F1B);
        setContentView(web);

        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setDatabaseEnabled(true);
        s.setMediaPlaybackRequiresUserGesture(false);
        s.setAllowFileAccess(false);
        s.setAllowContentAccess(false);
        s.setTextZoom(100);
        s.setUseWideViewPort(true);
        s.setLoadWithOverviewMode(true);

        web.addJavascriptInterface(new Bridge(), "AndroidApp");
        web.setWebViewClient(new WebViewClient() {
            @Override
            public WebResourceResponse shouldInterceptRequest(WebView view, WebResourceRequest req) {
                Uri u = req.getUrl();
                if (!HOST.equals(u.getHost())) return null;
                String p = u.getPath();
                if (p == null || p.equals("/") || p.isEmpty()) p = "/index.html";
                String type = mime(p);
                try {
                    InputStream in = getAssets().open("web" + p);
                    return new WebResourceResponse(type, type.startsWith("image/") || type.startsWith("font/") ? null : "utf-8", in);
                } catch (IOException e) {
                    return new WebResourceResponse("text/plain", "utf-8", 404, "Not Found", null, null);
                }
            }

            // เครื่องหน่วยความจำน้อยปิดตัวแสดงหน้าเว็บ: เปิดหน้าใหม่แทนแอปเด้งออก (หน้าเว็บจำเครื่องและโน้ตล่าสุดไว้เอง)
            @Override
            public boolean onRenderProcessGone(WebView view, android.webkit.RenderProcessGoneDetail detail) {
                gone = true;
                why = detail != null && detail.didCrash() ? "?gone=crash" : "?gone=mem";
                setContentView(new View(MainActivity.this));
                view.destroy();

                recreate();
                return true;
            }

            @Override
            public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest req) {
                Uri u = req.getUrl();
                if (HOST.equals(u.getHost())) return false;
                try { startActivity(new Intent(Intent.ACTION_VIEW, u)); } catch (Exception ignored) { }
                return true;
            }
        });
        web.setWebChromeClient(new WebChromeClient() {
            // กล่องข้อความ alert / confirm / prompt ของหน้าเว็บ: แสดงเป็นกล่องของ Android เอง (บางเครื่องไม่แสดงให้ถ้าไม่ได้กำหนดไว้)
            @Override
            public boolean onJsAlert(WebView v, String url, String msg, final android.webkit.JsResult r) {
                new android.app.AlertDialog.Builder(MainActivity.this).setMessage(msg).setCancelable(false)
                    .setPositiveButton("ตกลง", (d, w) -> r.confirm()).show();
                return true;
            }
            @Override
            public boolean onJsConfirm(WebView v, String url, String msg, final android.webkit.JsResult r) {
                new android.app.AlertDialog.Builder(MainActivity.this).setMessage(msg).setCancelable(false)
                    .setPositiveButton("ตกลง", (d, w) -> r.confirm())
                    .setNegativeButton("ยกเลิก", (d, w) -> r.cancel()).show();
                return true;
            }
            @Override
            public boolean onJsPrompt(WebView v, String url, String msg, String def, final android.webkit.JsPromptResult r) {
                final android.widget.EditText in = new android.widget.EditText(MainActivity.this);
                in.setSingleLine(true);
                if (def != null) in.setText(def);
                new android.app.AlertDialog.Builder(MainActivity.this).setMessage(msg).setView(in).setCancelable(false)
                    .setPositiveButton("ตกลง", (d, w) -> r.confirm(in.getText().toString()))
                    .setNegativeButton("ยกเลิก", (d, w) -> r.cancel()).show();
                return true;
            }
            @Override
            public boolean onShowFileChooser(WebView view, ValueCallback<Uri[]> cb, FileChooserParams params) {
                if (fileCallback != null) fileCallback.onReceiveValue(null);
                fileCallback = cb;
                Intent i = new Intent(Intent.ACTION_GET_CONTENT);
                i.addCategory(Intent.CATEGORY_OPENABLE);
                String[] at = params == null ? null : params.getAcceptTypes();
                boolean img = at != null && at.length > 0 && at[0] != null && at[0].startsWith("image/");
                i.setType(img ? "image/*" : "*/*");
                i.putExtra(Intent.EXTRA_ALLOW_MULTIPLE, params != null && params.getMode() == FileChooserParams.MODE_OPEN_MULTIPLE);
                try {
                    startActivityForResult(Intent.createChooser(i, img ? "เลือกภาพโน้ต" : "เลือกไฟล์เพลง"), PICK_FILE);
                } catch (Exception e) {
                    fileCallback = null;
                    return false;
                }
                return true;
            }
        });

        // โหลดหน้าใหม่เสมอ: หน้าเว็บจำเครื่องดนตรีและโน้ตล่าสุดไว้ใน localStorage แล้ว
        web.loadUrl(START + why);
        why = "";
        hideBars();
    }

    static String mime(String p) {
        String l = p.toLowerCase();
        if (l.endsWith(".html")) return "text/html";
        if (l.endsWith(".js")) return "application/javascript";
        if (l.endsWith(".json")) return "application/json";
        if (l.endsWith(".webmanifest")) return "application/manifest+json";
        if (l.endsWith(".css")) return "text/css";
        if (l.endsWith(".png")) return "image/png";
        if (l.endsWith(".svg")) return "image/svg+xml";
        if (l.endsWith(".webp")) return "image/webp";
        if (l.endsWith(".jpg") || l.endsWith(".jpeg")) return "image/jpeg";
        return "application/octet-stream";
    }

    void hideBars() {
        if (Build.VERSION.SDK_INT >= 30) {
            WindowInsetsController c = getWindow().getInsetsController();
            if (c != null) {
                c.hide(WindowInsets.Type.systemBars());
                c.setSystemBarsBehavior(WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE);
            }
        } else {
            getWindow().getDecorView().setSystemUiVisibility(
                View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY | View.SYSTEM_UI_FLAG_FULLSCREEN
                | View.SYSTEM_UI_FLAG_HIDE_NAVIGATION | View.SYSTEM_UI_FLAG_LAYOUT_STABLE);
        }
    }

    @Override
    public void onWindowFocusChanged(boolean hasFocus) {
        super.onWindowFocusChanged(hasFocus);
        if (hasFocus) hideBars();
    }

    // ปุ่มย้อนกลับ: ออกจากโหมดเต็มจอของแอปก่อน (จอแสดงผล / พิมพ์โน้ตเต็มจอ) ถ้าไม่มีจึงปิดแอป
    @Override
    public void onBackPressed() {
        web.evaluateJavascript(
            "(function(){var b=document.body,a=document.getElementById('ask');"
            + "if(a){a.close();return 1}"
            + "if(b.classList.contains('scFS')){document.getElementById('scFS').click();return 1}"
            + "if(b.classList.contains('neFS')){document.getElementById('neFS').click();return 1}"
            + "if(b.classList.contains('stage')){document.getElementById('sgExit').click();return 1}"
            + "return 0})()",
            v -> { if (!"1".equals(v)) { if (web.canGoBack()) web.goBack(); else leave(); } });
    }

    // ปัดขอบจอโดนคำสั่งย้อนกลับครั้งเดียวแอปต้องไม่ปิด: กดซ้ำภายใน 2.5 วินาทีจึงออก
    void leave() {
        long n = System.currentTimeMillis();
        if (n - lastBack < 2500) { finish(); return; }
        lastBack = n;
        Toast.makeText(this, "กดย้อนกลับอีกครั้งเพื่อออกจากแอป", Toast.LENGTH_SHORT).show();
    }

    @Override
    protected void onActivityResult(int req, int res, Intent data) {
        super.onActivityResult(req, res, data);
        if (req != PICK_FILE || fileCallback == null) return;
        Uri[] r = null;
        if (res == RESULT_OK && data != null && data.getClipData() != null && data.getClipData().getItemCount() > 0) {
            r = new Uri[data.getClipData().getItemCount()];
            for (int k = 0; k < r.length; k++) r[k] = data.getClipData().getItemAt(k).getUri();
        } else if (res == RESULT_OK && data != null && data.getData() != null) r = new Uri[]{data.getData()};
        fileCallback.onReceiveValue(r);
        fileCallback = null;
    }


    @Override
    protected void onPause() { super.onPause(); if (!gone) web.onPause(); }

    @Override
    protected void onResume() { super.onResume(); if (!gone) web.onResume(); hideBars(); }

    // หน้าเว็บเรียก AndroidApp.saveFile(ชื่อไฟล์, ข้อความ) ตอนกด "ส่งออกเพลง"
    class Bridge {
        @JavascriptInterface
        public boolean saveFile(String name, String text) {
            return write(name, text == null ? new byte[0] : text.getBytes(StandardCharsets.UTF_8));
        }

        // ไฟล์ที่ไม่ใช่ข้อความ เช่น โน้ตแบบ Word (.docx) ส่งมาเป็น base64
        @JavascriptInterface
        public boolean saveBytes(String name, String b64) {
            try { return write(name, android.util.Base64.decode(b64, android.util.Base64.DEFAULT)); } catch (Exception e) { return false; }
        }

        // ไฟล์ใหญ่ (เสียง WAV / MP3) ส่งมาทีละส่วน ไม่ให้หน่วยความจำเต็ม
        private OutputStream big;
        private String bigName;

        @JavascriptInterface
        public boolean fileOpen(String name) {
            fileClose();
            bigName = safe(name);
            try {
                if (Build.VERSION.SDK_INT >= 29) {
                    ContentValues v = new ContentValues();
                    v.put(MediaStore.MediaColumns.DISPLAY_NAME, bigName);
                    v.put(MediaStore.MediaColumns.MIME_TYPE, type(bigName));
                    v.put(MediaStore.MediaColumns.RELATIVE_PATH, Environment.DIRECTORY_DOWNLOADS);
                    Uri uri = getContentResolver().insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, v);
                    big = uri == null ? null : getContentResolver().openOutputStream(uri);
                } else {
                    File dir = Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS);
                    dir.mkdirs();
                    big = new FileOutputStream(new File(dir, bigName));
                }
            } catch (Exception e) { big = null; }
            if (big == null) tell(false, bigName);
            return big != null;
        }

        @JavascriptInterface
        public boolean fileAdd(String b64) {
            if (big == null) return false;
            try { big.write(android.util.Base64.decode(b64, android.util.Base64.DEFAULT)); return true; }
            catch (Exception e) { fileClose(); tell(false, bigName); return false; }
        }

        @JavascriptInterface
        public boolean fileEnd() {
            boolean ok = big != null && fileClose();
            tell(ok, bigName);
            return ok;
        }

        private boolean fileClose() {
            try { if (big != null) big.close(); return true; } catch (Exception e) { return false; } finally { big = null; }
        }

        private String safe(String name) {
            return name == null || name.isEmpty() ? "mtteacher-songs.json" : name.replaceAll("[\\\\/:*?\"<>|]", "_");
        }

        private String type(String n) {
            return n.endsWith(".mp3") ? "audio/mpeg" : n.endsWith(".wav") ? "audio/x-wav" : n.endsWith(".docx") ? "application/vnd.openxmlformats-officedocument.wordprocessingml.document" : n.endsWith(".html") ? "text/html" : "application/json";
        }

        private void tell(final boolean done, final String name) {
            runOnUiThread(() -> Toast.makeText(MainActivity.this,
                done ? "บันทึกไฟล์ไว้ในโฟลเดอร์ Download: " + name : "บันทึกไฟล์ไม่สำเร็จ", Toast.LENGTH_LONG).show());
        }

        private boolean write(String name, byte[] bytes) {
            String safe = name == null || name.isEmpty() ? "mtteacher-songs.json" : name.replaceAll("[\\\\/:*?\"<>|]", "_");
            boolean ok = false;
            try {
                if (Build.VERSION.SDK_INT >= 29) {
                    ContentValues v = new ContentValues();
                    v.put(MediaStore.MediaColumns.DISPLAY_NAME, safe);
                    v.put(MediaStore.MediaColumns.MIME_TYPE, type(safe));
                    v.put(MediaStore.MediaColumns.RELATIVE_PATH, Environment.DIRECTORY_DOWNLOADS);
                    Uri uri = getContentResolver().insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, v);
                    if (uri != null) {
                        try (OutputStream o = getContentResolver().openOutputStream(uri)) { o.write(bytes); }
                        ok = true;
                    }
                } else {
                    File dir = Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS);
                    dir.mkdirs();
                    try (FileOutputStream o = new FileOutputStream(new File(dir, safe))) { o.write(bytes); }
                    ok = true;
                }
            } catch (Exception e) {
                ok = false;
            }
            final boolean done = ok;
            runOnUiThread(() -> Toast.makeText(MainActivity.this,
                done ? "บันทึกไฟล์ไว้ในโฟลเดอร์ Download: " + safe : "บันทึกไฟล์ไม่สำเร็จ",
                Toast.LENGTH_LONG).show());
            return ok;
        }
    }
}
