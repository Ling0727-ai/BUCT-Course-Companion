package io.github.ling0727ai.buctcoursecompanion;

import android.app.Activity;
import android.content.Context;
import android.content.Intent;
import android.net.Uri;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.view.View;
import android.view.ViewGroup;
import android.webkit.CookieManager;
import android.webkit.URLUtil;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceRequest;
import android.webkit.WebSettings;
import android.webkit.WebStorage;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.Button;
import android.widget.LinearLayout;
import android.widget.TextView;
import android.widget.Toast;

import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.util.Locale;

public final class SchoolBrowserActivity extends Activity {
    private static final String COURSE_HOST = "course.buct.edu.cn";
    private static final String COURSE_ROOT = "https://" + COURSE_HOST;
    private static final String LOGIN = COURSE_ROOT + "/meol/homepage/common/sso_login.jsp";
    private static final String OLD_HOME = "/meol/homepage/student/index.jsp";
    private static final String HOME = "/meol/welcomepage/student/index.jsp";
    private static final int SAVE_ATTACHMENT = 1;

    private WebView web;
    private TextView pageHost;
    private String afterLogin;
    private PendingDownload pendingDownload;

    public static void open(Context context, String address, String cookies) {
        Intent intent = new Intent(context, SchoolBrowserActivity.class)
                .putExtra("address", address).putExtra("cookies", cookies);
        if (!(context instanceof Activity)) {
            intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
        }
        context.startActivity(intent);
    }

    public static String session(Context context, String probeURL) {
        CookieManager jar = CookieManager.getInstance();
        String scoped = jar.getCookie(probeURL);
        String root = jar.getCookie(COURSE_ROOT + "/");
        return WebSettings.getDefaultUserAgent(context) + "\n" + (scoped == null ? "" : scoped)
                + "\n" + (root == null ? "" : root);
    }

    public static void clearSession() {
        new Handler(Looper.getMainLooper()).post(() -> {
            CookieManager jar = CookieManager.getInstance();
            jar.removeAllCookies(removed -> jar.flush());
            WebStorage.getInstance().deleteAllData();
        });
    }

    @Override
    public void onCreate(Bundle savedState) {
        setTheme(android.R.style.Theme_Material_Light_NoActionBar);
        super.onCreate(savedState);
        String address = getIntent().getStringExtra("address");
        if (address == null || !isSchoolAddress(Uri.parse(address))) {
            toast("学校链接无效。");
            finish();
            return;
        }

        try {
            web = new WebView(this);
        } catch (RuntimeException unavailable) {
            toast("内置浏览器不可用，请检查 Android System WebView。");
            finish();
            return;
        }
        WebSettings settings = web.getSettings();
        settings.setJavaScriptEnabled(true);
        settings.setDomStorageEnabled(true);
        settings.setAllowFileAccess(false);
        settings.setAllowContentAccess(false);
        settings.setMixedContentMode(WebSettings.MIXED_CONTENT_NEVER_ALLOW);
        web.setWebChromeClient(new WebChromeClient());
        web.setWebViewClient(new SchoolNavigation());
        web.setDownloadListener((url, agent, disposition, mime, size) -> saveAttachment(url, agent, disposition, mime));
        setContentView(makeContent());

        CookieManager jar = CookieManager.getInstance();
        jar.setAcceptCookie(true);
        String cookies = getIntent().getStringExtra("cookies");
        if (cookies != null) {
            for (String line : cookies.split("\n")) {
                int separator = line.indexOf('\t');
                if (separator > 0) {
                    jar.setCookie(line.substring(0, separator), line.substring(separator + 1));
                }
            }
            if (!cookies.isEmpty()) {
                jar.flush();
            }
            getIntent().removeExtra("cookies");
        }
        if (savedState != null) {
            afterLogin = savedState.getString("afterLogin");
            if (web.restoreState(savedState) != null) {
                return;
            }
        }
        Uri target = Uri.parse(address);
        if (!address.equals(LOGIN) && COURSE_HOST.equals(target.getHost()) && jar.getCookie(COURSE_ROOT + "/meol/") == null) {
            afterLogin = address;
            web.loadUrl(LOGIN);
        } else {
            web.loadUrl(address);
        }
    }

    private LinearLayout makeContent() {
        LinearLayout page = new LinearLayout(this);
        page.setOrientation(LinearLayout.VERTICAL);
        page.setSystemUiVisibility(View.SYSTEM_UI_FLAG_LAYOUT_STABLE | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN
                | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION);
        page.setOnApplyWindowInsetsListener((view, insets) -> {
            view.setPadding(insets.getSystemWindowInsetLeft(), insets.getSystemWindowInsetTop(),
                    insets.getSystemWindowInsetRight(), insets.getSystemWindowInsetBottom());
            return insets.consumeSystemWindowInsets();
        });
        LinearLayout controls = new LinearLayout(this);
        addButton(controls, "返回课伴", this::finish);
        addButton(controls, "后退", this::onBackPressed);
        addButton(controls, "刷新", () -> web.reload());
        page.addView(controls);
        pageHost = new TextView(this);
        pageHost.setPadding(16, 0, 16, 8);
        page.addView(pageHost);
        page.addView(web, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1));
        return page;
    }

    private void addButton(LinearLayout container, String title, Runnable action) {
        Button button = new Button(this);
        button.setText(title);
        button.setOnClickListener(view -> action.run());
        container.addView(button, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1));
    }

    @Override
    public void onBackPressed() {
        if (web != null && web.canGoBack()) {
            web.goBack();
        } else {
            finish();
        }
    }

    @Override
    protected void onSaveInstanceState(Bundle state) {
        super.onSaveInstanceState(state);
        if (web != null) {
            web.saveState(state);
            state.putString("afterLogin", afterLogin);
        }
        if (pendingDownload != null) {
            state.putString("downloadURL", pendingDownload.address);
            state.putString("downloadAgent", pendingDownload.agent);
        }
    }

    @Override
    protected void onRestoreInstanceState(Bundle state) {
        super.onRestoreInstanceState(state);
        String address = state.getString("downloadURL");
        if (address != null) {
            pendingDownload = new PendingDownload(address, state.getString("downloadAgent"));
        }
    }

    @Override
    protected void onDestroy() {
        if (web != null) {
            ((ViewGroup) web.getParent()).removeView(web);
            web.destroy();
        }
        super.onDestroy();
    }

    private static boolean isSchoolAddress(Uri address) {
        String host = address.getHost();
        if (!"https".equals(address.getScheme()) || address.getUserInfo() != null || host == null
                || (address.getPort() != -1 && address.getPort() != 443)) {
            return false;
        }
        host = host.toLowerCase(Locale.ROOT);
        return host.equals("buct.edu.cn") || host.endsWith(".buct.edu.cn") || host.equals("mailh.qiye.163.com");
    }

    private final class SchoolNavigation extends WebViewClient {
        @Override
        public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
            return blockNavigation(request.getUrl(), request.isForMainFrame());
        }

        @Override
        public boolean shouldOverrideUrlLoading(WebView view, String address) {
            return blockNavigation(Uri.parse(address), true);
        }

        private boolean blockNavigation(Uri address, boolean mainFrame) {
	        if (!mainFrame && "https".equals(address.getScheme())) {
	            return false;
	        }
            if (isSchoolAddress(address)) {
                return false;
            }
            if (mainFrame) {
                toast("此页面不属于学校服务。");
            }
            return true;
        }

        @Override
        public void onPageStarted(WebView view, String url, android.graphics.Bitmap favicon) {
            Uri address = Uri.parse(url);
            pageHost.setText(address.getHost());
            if (COURSE_HOST.equals(address.getHost()) && OLD_HOME.equals(address.getPath())) {
                view.loadUrl(address.buildUpon().path(HOME).build().toString());
            }
        }

        @Override
        public void onPageFinished(WebView view, String url) {
            Uri address = Uri.parse(url);
            if (afterLogin != null && COURSE_HOST.equals(address.getHost()) && HOME.equals(address.getPath())) {
                String destination = afterLogin;
                afterLogin = null;
                if (!destination.equals(url)) {
                    view.loadUrl(destination);
                }
            }
        }
    }

    private static final class PendingDownload {
        final String address;
        final String agent;

        PendingDownload(String address, String agent) {
            this.address = address;
            this.agent = agent;
        }
    }

    private void saveAttachment(String address, String agent, String disposition, String mime) {
        if (pendingDownload != null || !isSchoolAddress(Uri.parse(address))) {
            return;
        }
        pendingDownload = new PendingDownload(address, agent);
        Intent picker = new Intent(Intent.ACTION_CREATE_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE)
                .setType(mime == null || mime.isEmpty() ? "application/octet-stream" : mime)
                .putExtra(Intent.EXTRA_TITLE, URLUtil.guessFileName(address, disposition, mime));
        try {
            startActivityForResult(picker, SAVE_ATTACHMENT);
        } catch (android.content.ActivityNotFoundException unavailable) {
            pendingDownload = null;
            toast("无法打开文件保存位置。");
        }
    }

    @Override
    protected void onActivityResult(int request, int result, Intent data) {
        super.onActivityResult(request, result, data);
        if (request != SAVE_ATTACHMENT) {
            return;
        }
        PendingDownload download = pendingDownload;
        pendingDownload = null;
        if (result != RESULT_OK || download == null || data == null || data.getData() == null) {
            return;
        }
        Uri destination = data.getData();
        new Thread(() -> {
            String message;
            try {
                downloadAttachment(download, destination);
                message = "附件已保存。";
            } catch (IOException | SecurityException error) {
                message = "无法保存附件，请检查学校登录状态后重试。";
            }
            final String feedback = message;
            runOnUiThread(() -> toast(feedback));
        }, "school-attachment").start();
    }

    private void downloadAttachment(PendingDownload download, Uri destination) throws IOException {
        URL url = new URL(download.address);
        for (int redirects = 0; redirects < 10; redirects++) {
            if (!isSchoolAddress(Uri.parse(url.toString()))) {
                throw new IOException("Attachment URL outside school services");
            }
            HttpURLConnection connection = (HttpURLConnection) url.openConnection();
            try {
                connection.setInstanceFollowRedirects(false);
                connection.setConnectTimeout(20000);
                connection.setReadTimeout(20000);
                connection.setRequestProperty("User-Agent", download.agent);
                String cookies = CookieManager.getInstance().getCookie(url.toString());
                if (cookies != null) {
                    connection.setRequestProperty("Cookie", cookies);
                }
                int status = connection.getResponseCode();
                String redirect = connection.getHeaderField("Location");
                if (status >= 300 && status < 400 && redirect != null) {
                    url = new URL(url, redirect);
                    continue;
                }
                if (status != 200) {
                    throw new IOException("Attachment download failed");
                }
                try (InputStream source = connection.getInputStream();
                     OutputStream output = getContentResolver().openOutputStream(destination, "wt")) {
                    if (output == null) {
                        throw new IOException("Attachment destination unavailable");
                    }
                    byte[] buffer = new byte[8192];
                    int size;
                    while ((size = source.read(buffer)) != -1) {
                        output.write(buffer, 0, size);
                    }
                    return;
                }
            } finally {
                connection.disconnect();
            }
        }
        throw new IOException("Too many attachment redirects");
    }

    private void toast(String message) {
        Toast.makeText(this, message, Toast.LENGTH_SHORT).show();
    }
}
