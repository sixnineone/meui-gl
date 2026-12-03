package dev.flipmode.meui.platform;

import android.app.Activity;
import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.content.Context;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.content.res.Configuration;
import android.hardware.biometrics.BiometricManager;
import android.hardware.biometrics.BiometricPrompt;
import android.hardware.fingerprint.FingerprintManager;
import android.location.Location;
import android.location.LocationListener;
import android.location.LocationManager;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.os.Build;
import android.hardware.Sensor;
import android.hardware.SensorEvent;
import android.hardware.SensorEventListener;
import android.hardware.SensorManager;
import android.os.CancellationSignal;
import android.view.View;
import android.view.Window;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import org.libsdl.app.SDLActivity;

/**
 * The framework's Android activity: SDLActivity plus the callbacks SDL does not
 * forward to native code.
 *
 * <p>An app declares THIS class in its manifest instead of {@code SDLActivity}.
 * Permission results are the reason it exists: {@code onRequestPermissionsResult}
 * is the only reliable signal that the user answered, and SDLActivity does not
 * pass it on. (Polling {@code checkSelfPermission} cannot substitute — a grant
 * changes the value but a denial leaves it identical, so a denial would be
 * indistinguishable from "still waiting".)
 *
 * <p>The static helpers are what the Go side calls through JNI. They live here
 * rather than in separate classes because {@code SDLActivity.mSingleton} is
 * protected: a subclass can reach it, a stranger cannot.
 *
 * <p>Everything here is written against the platform SDK only. That is
 * deliberate — androidx would mean shipping and resolving AARs, and nothing
 * these helpers do needs it.
 */
public class MeuiActivity extends SDLActivity {
    /** Our request code; anything unique will do. */
    public static final int REQUEST_CODE = 0x4D65; // 'Me'

    private static final String CHANNEL_ID = "meui.default";
    private static final String PERMISSION_PREFS = "meui.permissions";

    private static native void nativePermissionResult(int requestCode, int[] grantResults);

    // --- system bars and edge-to-edge -------------------------------------

    /**
     * Draws the app behind the system bars.
     *
     * <p>Android 15 ENFORCES this, and below 15 it has to be asked for. The two
     * spellings are the same idea: {@code setDecorFitsSystemWindows(false)} on API 30+,
     * and the LAYOUT_FULLSCREEN / LAYOUT_HIDE_NAVIGATION flags before that. The app then
     * owns the whole screen and is responsible for keeping its content out of the insets,
     * which the toolkit already does from {@code Window.Insets()}.
     *
     * <p>Takes a String rather than a boolean so it can use the existing
     * {@code meui_call_bool_str} JNI helper, which is the only one that passes an
     * argument. Returns true when the request was posted.
     */
    public static boolean setEdgeToEdge(String on) {
        final boolean enable = "1".equals(on);
        final Activity a = mSingleton;
        if (a == null) {
            return false;
        }
        a.runOnUiThread(new Runnable() {
            @Override
            public void run() {
                Window w = a.getWindow();
                if (w == null) {
                    return;
                }
                if (Build.VERSION.SDK_INT >= 30) {
                    w.setDecorFitsSystemWindows(!enable);
                } else {
                    View v = w.getDecorView();
                    if (enable) {
                        v.setSystemUiVisibility(
                            View.SYSTEM_UI_FLAG_LAYOUT_STABLE
                            | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN
                            | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION);
                    } else {
                        v.setSystemUiVisibility(View.SYSTEM_UI_FLAG_VISIBLE);
                    }
                }
            }
        });
        return true;
    }

    /**
     * Sets whether the system-bar ICONS are light or dark, which is a property of what is
     * behind them and not of the app's theme: an app drawing a white surface behind the
     * status bar needs DARK icons, whatever its own theme says.
     *
     * <p>{@code "auto"} follows the SYSTEM's own light/dark preference. It is resolved
     * HERE rather than in Go because the system configuration is only readable on this
     * side — and it is resolved at CALL time, so an app that wants to keep following a
     * system change re-applies it on the change (the seam reports the mode through
     * {@code SystemTheme()}).
     *
     * @param mode "light" for dark icons on a light background, "dark" for light icons on
     *             a dark one, anything else to follow the system.
     */
    public static boolean setSystemBarAppearance(String mode) {
        final Activity a = mSingleton;
        if (a == null) {
            return false;
        }
        final boolean darkIcons;
        if ("light".equals(mode)) {
            darkIcons = true;
        } else if ("dark".equals(mode)) {
            darkIcons = false;
        } else {
            // Light SYSTEM theme means a light background, which means dark icons.
            int night = a.getResources().getConfiguration().uiMode
                    & Configuration.UI_MODE_NIGHT_MASK;
            darkIcons = night == Configuration.UI_MODE_NIGHT_NO;
        }
        a.runOnUiThread(new Runnable() {
            @Override
            public void run() {
                Window w = a.getWindow();
                if (w == null) {
                    return;
                }
                if (Build.VERSION.SDK_INT >= 30) {
                    WindowInsetsController c = w.getInsetsController();
                    if (c == null) {
                        return;
                    }
                    int mask = WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS
                             | WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS;
                    c.setSystemBarsAppearance(darkIcons ? mask : 0, mask);
                } else {
                    View v = w.getDecorView();
                    int flags = v.getSystemUiVisibility();
                    if (darkIcons) {
                        flags |= View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR;
                    } else {
                        flags &= ~View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR;
                    }
                    v.setSystemUiVisibility(flags);
                }
            }
        });
        return true;
    }

    // --- display density --------------------------------------------------

    /**
     * The display density in thousandths (2625 for a 2.625x phone).
     *
     * <p>Returned as an int because the JNI bridge only has int/string calls.
     * Zero when the activity does not exist yet, which the Go side treats as
     * scale 1 rather than dividing by zero.
     */
    public static int densityMilli() {
        android.content.res.Resources r = mSingleton != null
            ? mSingleton.getResources() : android.content.res.Resources.getSystem();
        return Math.round(r.getDisplayMetrics().density * 1000f);
    }

    // --- the IME ----------------------------------------------------------

    /**
     * The on-screen keyboard's current inset in pixels, or 0 when it is down.
     *
     * <p>This is ours because SDL's safe area does NOT include the IME: its Android
     * backend builds the safe area from {@code systemBars() | systemGestures() |
     * mandatorySystemGestures() | tappableElement() | displayCutout()} and stops there.
     *
     * <p>It is captured from the decor view's inset DISPATCH (see onCreate) rather than
     * read from {@code getRootWindowInsets()} on demand. The on-demand read returned 0
     * with the IME plainly up, and so did {@code getWindowVisibleDisplayFrame()}: the
     * value only appears in a dispatch, and the decor view's cached insets are not the
     * copy the IME updates. Capturing it also makes this a field read, so the Go side
     * can poll it every frame for free.
     *
     * <p>API 30+ only. Below that there is no reliable way to tell the IME from the
     * navigation bar, and 0 ("unknown") is the honest answer rather than a guess that
     * would move the shell's bar by the wrong amount.
     */
    public static int keyboardInset() {
        return sKeyboardInset;
    }

    /** The IME inset from the most recent inset dispatch; see {@link #keyboardInset}. */
    private static volatile int sKeyboardInset = 0;

    // System-bar + display-cutout insets, captured from the same dispatch. Unlike
    // SDL's safe area these deliberately EXCLUDE the side system-gesture regions:
    // drawing under an edge-back gesture is normal, and including those regions
    // letterboxed the content by 78px on each side of a 1080px phone.
    private static volatile int sSafeLeft = 0;
    private static volatile int sSafeTop = 0;
    private static volatile int sSafeRight = 0;
    private static volatile int sSafeBottom = 0;
    private static volatile boolean sSafeKnown = false;

    // -1 means "no dispatch yet" (or API < 30), so the Go side falls back to
    // SDL's safe area rather than treating an uninitialised zero as full screen.
    public static int safeInsetLeft() { return sSafeKnown ? sSafeLeft : -1; }
    public static int safeInsetTop() { return sSafeKnown ? sSafeTop : -1; }
    public static int safeInsetRight() { return sSafeKnown ? sSafeRight : -1; }
    public static int safeInsetBottom() { return sSafeKnown ? sSafeBottom : -1; }

    @Override
    protected void onCreate(android.os.Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        if (Build.VERSION.SDK_INT < 30) {
            return;
        }
        View decor = getWindow() == null ? null : getWindow().getDecorView();
        if (decor == null) {
            return;
        }
        decor.setOnApplyWindowInsetsListener(new View.OnApplyWindowInsetsListener() {
            @Override
            public WindowInsets onApplyWindowInsets(View v, WindowInsets insets) {
                sKeyboardInset = insets.getInsets(WindowInsets.Type.ime()).bottom;
                android.graphics.Insets safe = insets.getInsets(
                    WindowInsets.Type.systemBars() | WindowInsets.Type.displayCutout());
                sSafeLeft = safe.left;
                sSafeTop = safe.top;
                sSafeRight = safe.right;
                sSafeBottom = safe.bottom;
                // The navigation bar reports 0 while it is hidden, but the
                // mandatory gesture strip is still there. Keep labels out of it.
                int gestureBottom = insets.getInsets(
                    WindowInsets.Type.mandatorySystemGestures()).bottom;
                if (gestureBottom > sSafeBottom) {
                    sSafeBottom = gestureBottom;
                }
                sSafeKnown = true;
                // Returned UNCHANGED, not consumed: consuming them here would starve
                // SDL's own surface listener and the toolkit's safe area would go to
                // zero.
                return insets;
            }
        });
    }

    private static boolean sNetworkCallback;

    private static native void nativeConnectivityChanged(int online, int metered, int type);

    /** Install the network callback once; safe to call before the activity exists. */
    public static boolean ensureNetworkCallback() {
        Activity a = mSingleton;
        if (a == null) return false;
        synchronized (MeuiActivity.class) {
            if (sNetworkCallback) return true;
            ConnectivityManager cm =
                    (ConnectivityManager) a.getSystemService(Context.CONNECTIVITY_SERVICE);
            if (cm == null) return false;
            try {
                cm.registerDefaultNetworkCallback(new ConnectivityManager.NetworkCallback() {
                    @Override public void onAvailable(Network n) { pushNetwork(); }
                    @Override public void onLost(Network n) { pushNetwork(); }
                    @Override public void onCapabilitiesChanged(Network n, NetworkCapabilities c) {
                        pushNetwork();
                    }
                });
                sNetworkCallback = true;
                return true;
            } catch (Exception e) {
                return false;
            }
        }
    }

    private static void pushNetwork() {
        nativeConnectivityChanged(
                networkOnline() ? 1 : 0,
                networkMetered() ? 1 : 0,
                networkType());
    }

    /** 0 unknown, 1 none, 2 wifi, 3 cellular, 4 ethernet, 5 vpn, 6 other. */
    public static int networkType() {
        Activity a = mSingleton;
        if (a == null) return 0;
        ConnectivityManager cm =
                (ConnectivityManager) a.getSystemService(Context.CONNECTIVITY_SERVICE);
        if (cm == null) return 0;
        Network n = cm.getActiveNetwork();
        if (n == null) return 1;
        NetworkCapabilities caps = cm.getNetworkCapabilities(n);
        if (caps == null) return 0;
        if (caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) return 5;
        if (caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)) return 2;
        if (caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR)) return 3;
        if (caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)) return 4;
        return 6;
    }

    // --- permissions ------------------------------------------------------

    /**
     * The current status of one permission, without prompting.
     *
     * @return 0 granted, -1 denied, -2 when there is no activity yet
     *         (PackageManager.PERMISSION_GRANTED / _DENIED).
     */
    public static int permissionStatus(String permission) {
        Activity a = mSingleton;
        if (a == null) {
            return -2;
        }
        return a.checkSelfPermission(permission);
    }

    /** API level as an int; the Go permission mapper uses it for fallbacks. */
    public static int sdkInt() {
        return Build.VERSION.SDK_INT;
    }

    /**
     * Rich permission state: 0 granted, 1 not determined, 2 denied (rationale
     * should be shown), 3 blocked ("don't ask again" or policy), -2 no activity.
     *
     * <p>Android does not distinguish "never asked" from "asked and refused" in
     * checkSelfPermission. The requested flag lives in SharedPreferences; the
     * rationale flag is the platform's own answer.
     */
    public static int permissionState(String permission) {
        Activity a = mSingleton;
        if (a == null) return -2;
        if (a.checkSelfPermission(permission) == PackageManager.PERMISSION_GRANTED) {
            return 0;
        }
        boolean asked = a.getSharedPreferences(PERMISSION_PREFS, Context.MODE_PRIVATE)
                .getBoolean(permission, false);
        if (!asked) return 1;
        return a.shouldShowRequestPermissionRationale(permission) ? 2 : 3;
    }

    /** True when Android recommends a rationale before asking again. */
    public static boolean shouldExplainPermission(String permission) {
        Activity a = mSingleton;
        if (a == null) return false;
        return a.checkSelfPermission(permission) != PackageManager.PERMISSION_GRANTED
                && a.shouldShowRequestPermissionRationale(permission);
    }

    private static void markPermissionAsked(Activity a, String permission) {
        a.getSharedPreferences(PERMISSION_PREFS, Context.MODE_PRIVATE)
                .edit().putBoolean(permission, true).apply();
    }

    /**
     * Ask the user. Safe to call from any thread: runOnUiThread posts the actual
     * request to the Android main thread, which is where requestPermissions
     * belongs — the Go UI thread is SDL's own pthread, not the main thread.
     *
     * @return true when the request was posted
     */
    public static boolean requestPermission(final String permission) {
        final Activity a = mSingleton;
        if (a == null) {
            return false;
        }
        markPermissionAsked(a, permission);
        a.runOnUiThread(new Runnable() {
            @Override
            public void run() {
                a.requestPermissions(new String[] { permission }, REQUEST_CODE);
            }
        });
        return true;
    }

    // --- lifecycle --------------------------------------------------------

    private static native void nativeLifecycleChanged(int state);
    private static native void nativeAppLowMemory();
    private static native void nativeOrientationChanged(int orientation);

    @Override
    protected void onResume() {
        super.onResume();
        nativeLifecycleChanged(0); // active
    }

    @Override
    protected void onPause() {
        nativeLifecycleChanged(2); // background
        super.onPause();
    }

    @Override
    public void onLowMemory() {
        nativeAppLowMemory();
        super.onLowMemory();
    }

    @Override
    protected void onDestroy() {
        nativeLifecycleChanged(3); // terminating
        super.onDestroy();
    }

    @Override
    public void onConfigurationChanged(Configuration newConfig) {
        super.onConfigurationChanged(newConfig);
        nativeOrientationChanged(newConfig.orientation);
    }

    @Override
    public void onRequestPermissionsResult(int requestCode, String[] permissions, int[] grantResults) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults);
        if (requestCode == REQUEST_CODE) {
            nativePermissionResult(requestCode, grantResults);
        }
    }

    // --- connectivity -----------------------------------------------------

    /** True when there is a network with validated internet access. */
    public static boolean networkOnline() {
        Activity a = mSingleton;
        if (a == null) {
            return false;
        }
        ConnectivityManager cm =
                (ConnectivityManager) a.getSystemService(Context.CONNECTIVITY_SERVICE);
        if (cm == null) {
            return false;
        }
        Network n = cm.getActiveNetwork();
        if (n == null) {
            return false;
        }
        NetworkCapabilities caps = cm.getNetworkCapabilities(n);
        return caps != null && caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET);
    }

    /** True when the active network is metered — mobile data, or a metered hotspot. */
    public static boolean networkMetered() {
        Activity a = mSingleton;
        if (a == null) {
            return false;
        }
        ConnectivityManager cm =
                (ConnectivityManager) a.getSystemService(Context.CONNECTIVITY_SERVICE);
        if (cm == null) {
            return false;
        }
        return cm.isActiveNetworkMetered();
    }

    // --- sharing ----------------------------------------------------------

    /**
     * Open the system share sheet with text and an optional URL.
     *
     * @return true when the chooser was launched
     */
    public static boolean shareText(String text, String url) {
        Activity a = mSingleton;
        if (a == null) {
            return false;
        }
        String body = text == null ? "" : text;
        if (url != null && !url.isEmpty()) {
            body = body.isEmpty() ? url : body + "\n" + url;
        }
        Intent send = new Intent(Intent.ACTION_SEND);
        send.setType("text/plain");
        send.putExtra(Intent.EXTRA_TEXT, body);
        Intent chooser = Intent.createChooser(send, null);
        chooser.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
        try {
            a.startActivity(chooser);
        } catch (android.content.ActivityNotFoundException e) {
            // A device with nothing registered for ACTION_SEND. Reporting it beats
            // crashing the app on a share button.
            return false;
        }
        return true;
    }

    /** Share one content:// document with an optional caption. */
    public static boolean shareUri(String uri, String text) {
        Activity a = mSingleton;
        if (a == null || uri == null) return false;
        try {
            android.net.Uri u = android.net.Uri.parse(uri);
            String mime = a.getContentResolver().getType(u);
            if (mime == null || mime.isEmpty()) mime = "application/octet-stream";
            Intent send = new Intent(Intent.ACTION_SEND);
            send.setType(mime);
            send.putExtra(Intent.EXTRA_STREAM, u);
            if (text != null && !text.isEmpty()) send.putExtra(Intent.EXTRA_TEXT, text);
            send.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
            Intent chooser = Intent.createChooser(send, null);
            chooser.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
            a.startActivity(chooser);
            return true;
        } catch (Exception e) {
            return false;
        }
    }

    // --- accessibility ----------------------------------------------------

    private static final class A11yNode {
        String id, label, role;
        int x, y, w, h;
        boolean clickable;
    }

    private static final java.util.List<A11yNode> sA11yNodes =
            new java.util.ArrayList<>();
    private static android.view.View sA11yHost;
    private static android.view.accessibility.AccessibilityNodeProvider sA11yProvider;

    private static native void nativeAccessibilityAction(String id);

    private static void installAccessibilityProvider(final Activity a) {
        if (sA11yProvider != null) return;
        sA11yProvider = new android.view.accessibility.AccessibilityNodeProvider() {
            @Override
            public android.view.accessibility.AccessibilityNodeInfo createAccessibilityNodeInfo(int virtualViewId) {
                if (virtualViewId == HOST_VIEW_ID) {
                    android.view.accessibility.AccessibilityNodeInfo host =
                            android.view.accessibility.AccessibilityNodeInfo.obtain(sA11yHost);
                    host.setClassName("android.view.ViewGroup");
                    host.setPackageName(a.getPackageName());
                    synchronized (sA11yNodes) {
                        for (int i = 0; i < sA11yNodes.size(); i++) {
                            host.addChild(sA11yHost, i);
                        }
                    }
                    return host;
                }
                synchronized (sA11yNodes) {
                    if (virtualViewId < 0 || virtualViewId >= sA11yNodes.size()) return null;
                    A11yNode n = sA11yNodes.get(virtualViewId);
                    android.view.accessibility.AccessibilityNodeInfo info =
                            android.view.accessibility.AccessibilityNodeInfo.obtain(sA11yHost, virtualViewId);
                    info.setSource(sA11yHost, virtualViewId);
                    info.setPackageName(a.getPackageName());
                    info.setClassName("button".equals(n.role)
                            ? "android.widget.Button" : "android.view.View");
                    info.setText(n.label);
                    info.setContentDescription(n.label);
                    info.setEnabled(true);
                    info.setFocusable(true);
                    info.setVisibleToUser(true);
                    int[] loc = new int[2];
                    sA11yHost.getLocationOnScreen(loc);
                    float density = a.getResources().getDisplayMetrics().density;
                    android.graphics.Rect r = new android.graphics.Rect(
                            loc[0] + Math.round(n.x * density),
                            loc[1] + Math.round(n.y * density),
                            loc[0] + Math.round((n.x + n.w) * density),
                            loc[1] + Math.round((n.y + n.h) * density));
                    info.setBoundsInScreen(r);
                    if (n.clickable) {
                        info.setClickable(true);
                        info.addAction(android.view.accessibility.AccessibilityNodeInfo.ACTION_CLICK);
                    }
                    return info;
                }
            }

            @Override
            public boolean performAction(int virtualViewId, int action, android.os.Bundle arguments) {
                if (action != android.view.accessibility.AccessibilityNodeInfo.ACTION_CLICK) return false;
                synchronized (sA11yNodes) {
                    if (virtualViewId < 0 || virtualViewId >= sA11yNodes.size()) return false;
                    A11yNode n = sA11yNodes.get(virtualViewId);
                    if (!n.clickable) return false;
                    nativeAccessibilityAction(n.id);
                    return true;
                }
            }
        };
        sA11yHost = a.getWindow().getDecorView();
        sA11yHost.setAccessibilityDelegate(new android.view.View.AccessibilityDelegate() {
            @Override
            public android.view.accessibility.AccessibilityNodeProvider getAccessibilityNodeProvider(
                    android.view.View host) {
                return sA11yProvider;
            }
        });
    }

    /**
     * Replace the virtual tree. The wire format is one node per line:
     * id	label	role	x	y	w	h	clickable. Tabs/newlines in labels are
     * flattened by the Go side.
     */
    public static boolean setAccessibilityNodes(String data) {
        Activity a = mSingleton;
        if (a == null) return false;
        installAccessibilityProvider(a);
        java.util.List<A11yNode> next = new java.util.ArrayList<>();
        if (data != null && !data.isEmpty()) {
            for (String line : data.split("\n")) {
                if (line.isEmpty()) continue;
                String[] f = line.split("\t", -1);
                if (f.length < 8) continue;
                A11yNode n = new A11yNode();
                n.id = f[0];
                n.label = f[1];
                n.role = f[2];
                n.x = parseInt(f[3]);
                n.y = parseInt(f[4]);
                n.w = parseInt(f[5]);
                n.h = parseInt(f[6]);
                n.clickable = "1".equals(f[7]);
                next.add(n);
            }
        }
        synchronized (sA11yNodes) {
            sA11yNodes.clear();
            sA11yNodes.addAll(next);
        }
        return true;
    }

    private static int parseInt(String s) {
        try { return Integer.parseInt(s); } catch (Exception e) { return 0; }
    }

    public static boolean accessibilityEnabled() {
        Activity a = mSingleton;
        if (a == null) return false;
        android.view.accessibility.AccessibilityManager am =
                (android.view.accessibility.AccessibilityManager)
                        a.getSystemService(Context.ACCESSIBILITY_SERVICE);
        return am != null && am.isEnabled();
    }

    public static boolean announce(String message) {
        Activity a = mSingleton;
        if (a == null || message == null || message.isEmpty()) return false;
        android.view.View v = a.getWindow().getDecorView();
        v.announceForAccessibility(message);
        return true;
    }

    // --- audio ------------------------------------------------------------

    private static android.media.AudioTrack sAudioTrack;
    private static android.media.AudioRecord sAudioRecord;
    private static volatile boolean sRecording;
    private static native void nativeAudioData(byte[] data);

    private static int audioChannelMask(int channels) {
        return channels == 2
                ? android.media.AudioFormat.CHANNEL_OUT_STEREO
                : android.media.AudioFormat.CHANNEL_OUT_MONO;
    }

    private static int audioRecordChannelMask(int channels) {
        return channels == 2
                ? android.media.AudioFormat.CHANNEL_IN_STEREO
                : android.media.AudioFormat.CHANNEL_IN_MONO;
    }

    public static boolean audioPlay(byte[] data, int rate, int channels) {
        if (data == null || data.length == 0 || rate <= 0) return false;
        audioStopPlayback();
        try {
            android.media.AudioFormat format = new android.media.AudioFormat.Builder()
                    .setSampleRate(rate)
                    .setEncoding(android.media.AudioFormat.ENCODING_PCM_16BIT)
                    .setChannelMask(audioChannelMask(channels))
                    .build();
            android.media.AudioTrack track = new android.media.AudioTrack.Builder()
                    .setAudioAttributes(new android.media.AudioAttributes.Builder()
                            .setUsage(android.media.AudioAttributes.USAGE_MEDIA)
                            .setContentType(android.media.AudioAttributes.CONTENT_TYPE_MUSIC)
                            .build())
                    .setAudioFormat(format)
                    .setTransferMode(android.media.AudioTrack.MODE_STREAM)
                    .build();
            sAudioTrack = track;
            track.play();
            final byte[] pcm = data;
            final android.media.AudioTrack playing = track;
            new Thread(new Runnable() {
                @Override public void run() {
                    try {
                        int off = 0;
                        while (off < pcm.length && sAudioTrack == playing) {
                            int n = playing.write(pcm, off, pcm.length - off);
                            if (n <= 0) break;
                            off += n;
                        }
                    } finally {
                        if (sAudioTrack == playing) {
                            sAudioTrack = null;
                            try { playing.stop(); } catch (Exception ignored) {}
                            playing.release();
                        }
                    }
                }
            }, "meui-audio-play").start();
            return true;
        } catch (Exception e) {
            return false;
        }
    }

    public static boolean audioStopPlayback() {
        android.media.AudioTrack t = sAudioTrack;
        sAudioTrack = null;
        if (t != null) {
            try { t.stop(); } catch (Exception ignored) {}
            t.release();
        }
        return true;
    }

    public static boolean audioRecordStart(int rate, int channels) {
        audioRecordStop();
        if (rate <= 0) return false;
        try {
            int min = android.media.AudioRecord.getMinBufferSize(rate,
                    audioRecordChannelMask(channels),
                    android.media.AudioFormat.ENCODING_PCM_16BIT);
            if (min <= 0) min = 4096;
            int size = Math.max(min * 2, 4096);
            android.media.AudioFormat format = new android.media.AudioFormat.Builder()
                    .setSampleRate(rate)
                    .setEncoding(android.media.AudioFormat.ENCODING_PCM_16BIT)
                    .setChannelMask(audioRecordChannelMask(channels))
                    .build();
            android.media.AudioRecord rec = new android.media.AudioRecord.Builder()
                    .setAudioSource(android.media.MediaRecorder.AudioSource.MIC)
                    .setAudioFormat(format)
                    .setBufferSizeInBytes(size)
                    .build();
            if (rec.getState() != android.media.AudioRecord.STATE_INITIALIZED) {
                rec.release();
                return false;
            }
            sAudioRecord = rec;
            sRecording = true;
            rec.startRecording();
            new Thread(new Runnable() {
                @Override public void run() {
                    byte[] buf = new byte[4096];
                    try {
                        while (sRecording && sAudioRecord == rec) {
                            int n = rec.read(buf, 0, buf.length);
                            if (n > 0) {
                                byte[] out = new byte[n];
                                System.arraycopy(buf, 0, out, 0, n);
                                nativeAudioData(out);
                            }
                        }
                    } finally {
                        if (sAudioRecord == rec) {
                            sAudioRecord = null;
                            sRecording = false;
                            try { rec.stop(); } catch (Exception ignored) {}
                            rec.release();
                        }
                    }
                }
            }, "meui-audio-record").start();
            return true;
        } catch (Exception e) {
            audioRecordStop();
            return false;
        }
    }

    public static boolean audioRecordStop() {
        sRecording = false;
        android.media.AudioRecord rec = sAudioRecord;
        sAudioRecord = null;
        if (rec != null) {
            try { rec.stop(); } catch (Exception ignored) {}
            rec.release();
        }
        return true;
    }

    // --- media picker -----------------------------------------------------

    private static final int PICK_IMAGE_REQUEST = 4712;
    private static final int CAPTURE_IMAGE_REQUEST = 4713;
    private static android.net.Uri sPendingCaptureUri;

    private static native void nativeImagePicked(String uri);
    private static native void nativeImageCaptured(String uri);

    /**
     * Open the system photo picker. API 33+ uses the real photo picker; older
     * devices fall back to ACTION_OPEN_DOCUMENT, which is still a native picker
     * and returns a persistable content:// URI.
     */
    public static boolean pickImage() {
        final Activity a = mSingleton;
        if (a == null) return false;
        a.runOnUiThread(new Runnable() {
            @Override public void run() {
                Intent intent;
                if (Build.VERSION.SDK_INT >= 33) {
                    intent = new Intent(android.provider.MediaStore.ACTION_PICK_IMAGES);
                } else {
                    intent = new Intent(Intent.ACTION_OPEN_DOCUMENT);
                    intent.addCategory(Intent.CATEGORY_OPENABLE);
                    intent.setType("image/*");
                    intent.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION
                            | Intent.FLAG_GRANT_PERSISTABLE_URI_PERMISSION);
                }
                try {
                    a.startActivityForResult(intent, PICK_IMAGE_REQUEST);
                } catch (Exception e) {
                    nativeImagePicked("");
                }
            }
        });
        return true;
    }

    /** Capture a photo into the user's Pictures collection. */
    public static boolean captureImage() {
        final Activity a = mSingleton;
        if (a == null) return false;
        a.runOnUiThread(new Runnable() {
            @Override public void run() {
                try {
                    String name = "meui-" + System.currentTimeMillis() + ".jpg";
                    android.content.ContentValues v = new android.content.ContentValues();
                    v.put(android.provider.MediaStore.Images.Media.DISPLAY_NAME, name);
                    v.put(android.provider.MediaStore.Images.Media.MIME_TYPE, "image/jpeg");
                    if (Build.VERSION.SDK_INT >= 29) {
                        v.put(android.provider.MediaStore.Images.Media.RELATIVE_PATH,
                                android.os.Environment.DIRECTORY_PICTURES + "/MeUI");
                    }
                    android.net.Uri uri = a.getContentResolver().insert(
                            android.provider.MediaStore.Images.Media.EXTERNAL_CONTENT_URI, v);
                    if (uri == null) {
                        nativeImageCaptured("");
                        return;
                    }
                    sPendingCaptureUri = uri;
                    Intent capture = new Intent(android.provider.MediaStore.ACTION_IMAGE_CAPTURE);
                    capture.putExtra(android.provider.MediaStore.EXTRA_OUTPUT, uri);
                    capture.addFlags(Intent.FLAG_GRANT_WRITE_URI_PERMISSION
                            | Intent.FLAG_GRANT_READ_URI_PERMISSION);
                    a.startActivityForResult(capture, CAPTURE_IMAGE_REQUEST);
                } catch (Exception e) {
                    sPendingCaptureUri = null;
                    nativeImageCaptured("");
                }
            }
        });
        return true;
    }

    @Override
    public void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if (requestCode == CAPTURE_IMAGE_REQUEST) {
            android.net.Uri uri = sPendingCaptureUri;
            sPendingCaptureUri = null;
            if (resultCode != Activity.RESULT_OK || uri == null) {
                if (uri != null) {
                    try { mSingleton.getContentResolver().delete(uri, null, null); } catch (Exception ignored) {}
                }
                nativeImageCaptured("");
                return;
            }
            nativeImageCaptured(uri.toString());
            return;
        }
        if (requestCode != PICK_IMAGE_REQUEST) return;
        if (resultCode != Activity.RESULT_OK || data == null || data.getData() == null) {
            nativeImagePicked("");
            return;
        }
        String uri = data.getData().toString();
        try {
            Activity a = mSingleton;
            if (a != null) {
                a.getContentResolver().takePersistableUriPermission(
                        data.getData(), Intent.FLAG_GRANT_READ_URI_PERMISSION);
            }
        } catch (Exception ignored) {
        }
        nativeImagePicked(uri);
    }

    // --- notifications ----------------------------------------------------

    /** True when the OS would actually show a notification from this app now. */
    public static boolean notificationsSupported() {
        Activity a = mSingleton;
        if (a == null) {
            return false;
        }
        NotificationManager nm =
                (NotificationManager) a.getSystemService(Context.NOTIFICATION_SERVICE);
        return nm != null && nm.areNotificationsEnabled();
    }

    /**
     * Post a notification.
     *
     * <p>Returns false when notifications are switched off (including the case
     * where POST_NOTIFICATIONS was never granted) rather than prompting: a
     * permission prompt belongs to the app's flow, not to a side effect.
     */
    public static boolean notify(String title, String body, int id) {
        return notifyEx(title, body, id, "meui.default", 1, "", "", "");
    }

    /**
     * Post with an explicit channel, importance (0 low, 1 default, 2 high) and
     * optional deep-link data. The channel is created once; Android does not
     * change a channel's importance afterwards.
     */
    public static boolean notifyEx(String title, String body, int id,
                                   String channel, int importance, String data,
                                   String actionTitles, String actionData) {
        Activity a = mSingleton;
        if (a == null) return false;
        NotificationManager nm =
                (NotificationManager) a.getSystemService(Context.NOTIFICATION_SERVICE);
        if (nm == null || !nm.areNotificationsEnabled()) return false;
        if (channel == null || channel.isEmpty()) channel = "meui.default";
        Notification.Builder b;
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            int imp = importance == 2 ? NotificationManager.IMPORTANCE_HIGH
                    : importance == 0 ? NotificationManager.IMPORTANCE_LOW
                    : NotificationManager.IMPORTANCE_DEFAULT;
            NotificationChannel ch = new NotificationChannel(channel, channel, imp);
            nm.createNotificationChannel(ch);
            b = new Notification.Builder(a, channel);
        } else {
            b = new Notification.Builder(a);
        }
        b.setContentTitle(title).setContentText(body)
                .setSmallIcon(android.R.drawable.ic_dialog_info)
                .setAutoCancel(true);
        if (data != null && !data.isEmpty()) {
            Intent open = new Intent(a, a.getClass());
            open.setData(android.net.Uri.parse(data));
            open.addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP | Intent.FLAG_ACTIVITY_CLEAR_TOP);
            android.app.PendingIntent pi = android.app.PendingIntent.getActivity(
                    a, id, open,
                    android.app.PendingIntent.FLAG_UPDATE_CURRENT
                            | android.app.PendingIntent.FLAG_IMMUTABLE);
            b.setContentIntent(pi);
        }
        if (actionTitles != null && !actionTitles.isEmpty()) {
            String[] titles = actionTitles.split("\\n", -1);
            String[] uris = actionData == null ? new String[0] : actionData.split("\\n", -1);
            int count = Math.min(3, Math.min(titles.length, uris.length));
            for (int i = 0; i < count; i++) {
                if (titles[i].isEmpty()) continue;
                Intent action = new Intent(a, a.getClass());
                if (!uris[i].isEmpty()) action.setData(android.net.Uri.parse(uris[i]));
                action.addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP | Intent.FLAG_ACTIVITY_CLEAR_TOP);
                android.app.PendingIntent api = android.app.PendingIntent.getActivity(
                        a, id * 10 + i + 1, action,
                        android.app.PendingIntent.FLAG_UPDATE_CURRENT
                                | android.app.PendingIntent.FLAG_IMMUTABLE);
                b.addAction(new Notification.Action.Builder(
                        android.R.drawable.ic_menu_send, titles[i], api).build());
            }
        }
        try {
            nm.notify(id, b.build());
        } catch (SecurityException e) {
            return false;
        }
        return true;
    }

    /** Remove a notification by id. */
    public static boolean cancelNotification(int id) {
        Activity a = mSingleton;
        if (a == null) return false;
        NotificationManager nm =
                (NotificationManager) a.getSystemService(Context.NOTIFICATION_SERVICE);
        if (nm == null) return false;
        nm.cancel(id);
        return true;
    }

    // --- location ---------------------------------------------------------

    private static LocationListener sLocationListener;

    static native void nativeLocation(double lat, double lon, double accuracy, long time);

    private static boolean sBackgroundLocation;

    public static boolean startBackgroundLocation(long interval, float distance) {
        Activity a = mSingleton;
        if (a == null) return false;
        if (Build.VERSION.SDK_INT >= 26) {
            Intent intent = new Intent(a, MeuiLocationService.class);
            intent.putExtra(MeuiLocationService.EXTRA_INTERVAL, interval);
            intent.putExtra(MeuiLocationService.EXTRA_DISTANCE, distance);
            try {
                a.startForegroundService(intent);
                sBackgroundLocation = true;
                return true;
            } catch (Exception e) {
                return false;
            }
        }
        return false;
    }

    public static boolean stopBackgroundLocation() {
        Activity a = mSingleton;
        if (a != null && sBackgroundLocation) {
            a.stopService(new Intent(a, MeuiLocationService.class));
        }
        sBackgroundLocation = false;
        return true;
    }

    /** Remove any active location listener. */
    public static boolean stopLocation() {
        Activity a = mSingleton;
        if (a != null && sLocationListener != null) {
            LocationManager lm =
                    (LocationManager) a.getSystemService(Context.LOCATION_SERVICE);
            if (lm != null) lm.removeUpdates(sLocationListener);
        }
        sLocationListener = null;
        stopBackgroundLocation();
        return true;
    }

    /**
     * Start fresh fixes from every enabled provider. This is foreground-only:
     * background delivery requires a foreground service, which the host owns.
     */
    public static boolean startLocation(long minTimeMs, float minDistance) {
        Activity a = mSingleton;
        if (a == null) return false;
        stopLocation();
        LocationManager lm = (LocationManager) a.getSystemService(Context.LOCATION_SERVICE);
        if (lm == null) return false;
        try {
            LocationListener listener = new LocationListener() {
                @Override public void onLocationChanged(Location l) {
                    nativeLocation(l.getLatitude(), l.getLongitude(),
                            l.getAccuracy(), l.getTime());
                }
                @Override public void onStatusChanged(String provider, int status, android.os.Bundle extras) {}
                @Override public void onProviderEnabled(String provider) {}
                @Override public void onProviderDisabled(String provider) {}
            };
            boolean started = false;
            for (String provider : lm.getProviders(true)) {
                try {
                    lm.requestLocationUpdates(provider, Math.max(0, minTimeMs),
                            Math.max(0, minDistance), listener, android.os.Looper.getMainLooper());
                    started = true;
                } catch (SecurityException ignored) {
                }
            }
            if (started) sLocationListener = listener;
            return started;
        } catch (Exception e) {
            return false;
        }
    }

    /** True when location services are on for the DEVICE (not per-app). */
    public static boolean locationEnabled() {
        Activity a = mSingleton;
        if (a == null) {
            return false;
        }
        LocationManager lm = (LocationManager) a.getSystemService(Context.LOCATION_SERVICE);
        if (lm == null) {
            return false;
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
            return lm.isLocationEnabled();
        }
        return lm.isProviderEnabled(LocationManager.GPS_PROVIDER)
                || lm.isProviderEnabled(LocationManager.NETWORK_PROVIDER);
    }

    /**
     * The most recent fix the OS already has, as {lat, lon, accuracyMetres,
     * ageMillis}, or null when there is none or the app may not read it.
     *
     * <p>It never starts a listener, so it cannot drain the battery, and it never
     * waits — which is what makes it safe to call from a frame.
     */
    public static double[] lastLocation() {
        Activity a = mSingleton;
        if (a == null) {
            return null;
        }
        LocationManager lm = (LocationManager) a.getSystemService(Context.LOCATION_SERVICE);
        if (lm == null) {
            return null;
        }
        Location best = null;
        for (String provider : lm.getProviders(true)) {
            Location l;
            try {
                l = lm.getLastKnownLocation(provider);
            } catch (SecurityException e) {
                continue; // not granted; try the next provider
            }
            if (l != null && (best == null || l.getTime() > best.getTime())) {
                best = l;
            }
        }
        if (best == null) {
            return null;
        }
        return new double[] {
            best.getLatitude(),
            best.getLongitude(),
            best.getAccuracy(),
            System.currentTimeMillis() - best.getTime(),
        };
    }

    // --- deep links -------------------------------------------------------

    private static native void nativeDeepLink(String url);

    /** The URI that launched this activity, or null. */
    public static String initialDeepLink() {
        Activity a = mSingleton;
        if (a == null || a.getIntent() == null) return null;
        return a.getIntent().getDataString();
    }

    @Override
    public void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        setIntent(intent);
        if (intent != null && intent.getDataString() != null) {
            nativeDeepLink(intent.getDataString());
        }
    }

    // --- secure storage ---------------------------------------------------

    private static final String SECURE_PREFS = "meui.secure";
    private static final String SECURE_KEY_ALIAS = "meui.secure.key";

    private static javax.crypto.SecretKey secureKey() throws Exception {
        java.security.KeyStore ks = java.security.KeyStore.getInstance("AndroidKeyStore");
        ks.load(null);
        if (!ks.containsAlias(SECURE_KEY_ALIAS)) {
            javax.crypto.KeyGenerator kg = javax.crypto.KeyGenerator.getInstance(
                    "AES", "AndroidKeyStore");
            kg.init(new android.security.keystore.KeyGenParameterSpec.Builder(
                    SECURE_KEY_ALIAS,
                    android.security.keystore.KeyProperties.PURPOSE_ENCRYPT
                            | android.security.keystore.KeyProperties.PURPOSE_DECRYPT)
                    .setBlockModes(android.security.keystore.KeyProperties.BLOCK_MODE_GCM)
                    .setEncryptionPaddings(
                            android.security.keystore.KeyProperties.ENCRYPTION_PADDING_NONE)
                    .build());
            kg.generateKey();
        }
        return (javax.crypto.SecretKey) ks.getKey(SECURE_KEY_ALIAS, null);
    }

    public static boolean secureSet(String key, byte[] value) {
        Activity a = mSingleton;
        if (a == null || key == null || value == null) return false;
        try {
            javax.crypto.Cipher c = javax.crypto.Cipher.getInstance("AES/GCM/NoPadding");
            c.init(javax.crypto.Cipher.ENCRYPT_MODE, secureKey());
            byte[] iv = c.getIV();
            byte[] ct = c.doFinal(value);
            byte[] packed = new byte[1 + iv.length + ct.length];
            packed[0] = (byte) iv.length;
            System.arraycopy(iv, 0, packed, 1, iv.length);
            System.arraycopy(ct, 0, packed, 1 + iv.length, ct.length);
            String encoded = android.util.Base64.encodeToString(packed, android.util.Base64.NO_WRAP);
            a.getSharedPreferences(SECURE_PREFS, Context.MODE_PRIVATE)
                    .edit().putString(key, encoded).apply();
            return true;
        } catch (Exception e) {
            return false;
        }
    }

    public static byte[] secureGet(String key) {
        Activity a = mSingleton;
        if (a == null || key == null) return null;
        String encoded = a.getSharedPreferences(SECURE_PREFS, Context.MODE_PRIVATE)
                .getString(key, null);
        if (encoded == null) return null;
        try {
            byte[] packed = android.util.Base64.decode(encoded, android.util.Base64.NO_WRAP);
            if (packed.length < 2) return null;
            int ivLen = packed[0] & 0xff;
            if (ivLen <= 0 || packed.length < 1 + ivLen) return null;
            byte[] iv = new byte[ivLen];
            byte[] ct = new byte[packed.length - 1 - ivLen];
            System.arraycopy(packed, 1, iv, 0, ivLen);
            System.arraycopy(packed, 1 + ivLen, ct, 0, ct.length);
            javax.crypto.Cipher c = javax.crypto.Cipher.getInstance("AES/GCM/NoPadding");
            c.init(javax.crypto.Cipher.DECRYPT_MODE, secureKey(),
                    new javax.crypto.spec.GCMParameterSpec(128, iv));
            return c.doFinal(ct);
        } catch (Exception e) {
            return null;
        }
    }

    public static boolean secureDelete(String key) {
        Activity a = mSingleton;
        if (a == null || key == null) return false;
        a.getSharedPreferences(SECURE_PREFS, Context.MODE_PRIVATE)
                .edit().remove(key).apply();
        return true;
    }

    // --- screen -----------------------------------------------------------

    /** Keep the display awake while the app is in front. */
    public static boolean setKeepAwake(String on) {
        final Activity a = mSingleton;
        if (a == null) return false;
        final boolean keep = "1".equals(on);
        a.runOnUiThread(new Runnable() {
            @Override public void run() {
                if (keep) {
                    a.getWindow().addFlags(android.view.WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
                } else {
                    a.getWindow().clearFlags(android.view.WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
                }
            }
        });
        return true;
    }

    /** Orientation lock by name: unlocked, portrait, landscape, current. */
    public static boolean setOrientationLock(String mode) {
        final Activity a = mSingleton;
        if (a == null) return false;
        int value;
        if ("portrait".equals(mode)) {
            value = android.content.pm.ActivityInfo.SCREEN_ORIENTATION_PORTRAIT;
        } else if ("landscape".equals(mode)) {
            value = android.content.pm.ActivityInfo.SCREEN_ORIENTATION_LANDSCAPE;
        } else if ("current".equals(mode)) {
            value = android.content.pm.ActivityInfo.SCREEN_ORIENTATION_LOCKED;
        } else {
            value = android.content.pm.ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED;
        }
        final int requested = value;
        a.runOnUiThread(new Runnable() {
            @Override public void run() {
                a.setRequestedOrientation(requested);
            }
        });
        return true;
    }

    // --- haptics ----------------------------------------------------------

    public static boolean hapticSupported() {
        Activity a = mSingleton;
        if (a == null) return false;
        if (Build.VERSION.SDK_INT >= 31) {
            android.os.VibratorManager vm =
                    (android.os.VibratorManager) a.getSystemService(Context.VIBRATOR_MANAGER_SERVICE);
            return vm != null && vm.getDefaultVibrator().hasVibrator();
        }
        android.os.Vibrator v = (android.os.Vibrator) a.getSystemService(Context.VIBRATOR_SERVICE);
        return v != null && v.hasVibrator();
    }

    /** 0 tap, 1 click, 2 success, 3 warning, 4 failure. */
    public static boolean hapticPlay(int effect) {
        Activity a = mSingleton;
        if (a == null) return false;
        android.os.Vibrator v;
        if (Build.VERSION.SDK_INT >= 31) {
            android.os.VibratorManager vm =
                    (android.os.VibratorManager) a.getSystemService(Context.VIBRATOR_MANAGER_SERVICE);
            if (vm == null) return false;
            v = vm.getDefaultVibrator();
        } else {
            v = (android.os.Vibrator) a.getSystemService(Context.VIBRATOR_SERVICE);
        }
        if (v == null || !v.hasVibrator()) return false;
        if (Build.VERSION.SDK_INT >= 29) {
            int id;
            switch (effect) {
                case 0: id = android.os.VibrationEffect.EFFECT_TICK; break;
                case 1: id = android.os.VibrationEffect.EFFECT_CLICK; break;
                case 2: id = android.os.VibrationEffect.EFFECT_DOUBLE_CLICK; break;
                case 3: id = android.os.VibrationEffect.EFFECT_HEAVY_CLICK; break;
                default: id = android.os.VibrationEffect.EFFECT_HEAVY_CLICK; break;
            }
            v.vibrate(android.os.VibrationEffect.createPredefined(id));
        } else {
            long ms = effect == 4 ? 120 : effect == 3 ? 45 : effect == 2 ? 60 : 20;
            v.vibrate(ms);
        }
        return true;
    }

    // --- sensors ----------------------------------------------------------

    private static final java.util.Map<Integer, SensorEventListener> sSensorListeners =
            new java.util.HashMap<>();

    private static native void nativeSensorData(int kind, float x, float y, float z);

    private static Sensor sensorFor(int kind) {
        Activity a = mSingleton;
        if (a == null) return null;
        SensorManager sm = (SensorManager) a.getSystemService(Context.SENSOR_SERVICE);
        if (sm == null) return null;
        switch (kind) {
            case 0: return sm.getDefaultSensor(Sensor.TYPE_ACCELEROMETER);
            case 1: return sm.getDefaultSensor(Sensor.TYPE_GYROSCOPE);
            case 2: return sm.getDefaultSensor(Sensor.TYPE_MAGNETIC_FIELD);
            case 3: return sm.getDefaultSensor(Sensor.TYPE_STEP_COUNTER);
            case 4: return sm.getDefaultSensor(Sensor.TYPE_PRESSURE);
            default: return null;
        }
    }

    public static boolean sensorAvailable(int kind) {
        return sensorFor(kind) != null;
    }

    public static boolean startSensor(final int kind) {
        return startSensor(kind, 1);
    }

    public static boolean startSensor(final int kind, int rate) {
        final Activity a = mSingleton;
        if (a == null) return false;
        synchronized (MeuiActivity.class) {
            if (sSensorListeners.containsKey(kind)) return true;
            final Sensor s = sensorFor(kind);
            if (s == null) return false;
            SensorEventListener l = new SensorEventListener() {
                @Override public void onSensorChanged(SensorEvent e) {
                    float x = e.values.length > 0 ? e.values[0] : 0f;
                    float y = e.values.length > 1 ? e.values[1] : 0f;
                    float z = e.values.length > 2 ? e.values[2] : 0f;
                    nativeSensorData(kind, x, y, z);
                }
                @Override public void onAccuracyChanged(Sensor sensor, int accuracy) {}
            };
            int delay;
            switch (rate) {
                case 0: delay = SensorManager.SENSOR_DELAY_NORMAL; break;
                case 2: delay = SensorManager.SENSOR_DELAY_GAME; break;
                case 3: delay = SensorManager.SENSOR_DELAY_UI; break;
                case 4: delay = SensorManager.SENSOR_DELAY_FASTEST; break;
                default: delay = SensorManager.SENSOR_DELAY_GAME; break;
            }
            SensorManager sm = (SensorManager) a.getSystemService(Context.SENSOR_SERVICE);
            if (sm == null || !sm.registerListener(l, s, delay)) {
                return false;
            }
            sSensorListeners.put(kind, l);
            return true;
        }
    }

    public static boolean stopSensor(int kind) {
        Activity a = mSingleton;
        synchronized (MeuiActivity.class) {
            SensorEventListener l = sSensorListeners.remove(kind);
            if (l == null) return true;
            if (a != null) {
                SensorManager sm = (SensorManager) a.getSystemService(Context.SENSOR_SERVICE);
                if (sm != null) sm.unregisterListener(l);
            }
            return true;
        }
    }

    // --- device info ------------------------------------------------------

    /**
     * Stable device/app description, newline-separated:
     * manufacturer, model, OS version, locale, package, versionName, versionCode.
     */
    public static String deviceInfo() {
        Activity a = mSingleton;
        if (a == null) return "";
        String versionName = "";
        String versionCode = "";
        try {
            android.content.pm.PackageInfo pi = a.getPackageManager()
                    .getPackageInfo(a.getPackageName(), 0);
            versionName = pi.versionName == null ? "" : pi.versionName;
            versionCode = Long.toString(
                    Build.VERSION.SDK_INT >= 28 ? pi.getLongVersionCode() : pi.versionCode);
        } catch (Exception ignored) {
        }
        return Build.MANUFACTURER + "\n"
                + Build.MODEL + "\n"
                + "Android " + Build.VERSION.RELEASE + " (API " + Build.VERSION.SDK_INT + ")\n"
                + java.util.Locale.getDefault().toLanguageTag() + "\n"
                + a.getPackageName() + "\n"
                + versionName + "\n"
                + versionCode;
    }

    // --- files ------------------------------------------------------------

    /** The app-private files directory, used as platform.AppDataDir's answer. */
    public static String filesDir() {
        Activity a = mSingleton;
        if (a == null) return "";
        java.io.File f = a.getFilesDir();
        return f == null ? "" : f.getAbsolutePath();
    }

    /**
     * Read a content:// document through the activity's ContentResolver.
     *
     * <p>Returns null on failure. The Go FileIO bridge copies the bytes and
     * releases this array immediately; documents should still be read
     * incrementally if they are large, but the seam's current FileIO contract is
     * whole-file.
     */
    public static byte[] readUri(String uri) {
        Activity a = mSingleton;
        if (a == null || uri == null) return null;
        try {
            java.io.InputStream in = a.getContentResolver().openInputStream(
                    android.net.Uri.parse(uri));
            if (in == null) return null;
            try {
                java.io.ByteArrayOutputStream out = new java.io.ByteArrayOutputStream();
                byte[] buf = new byte[16 * 1024];
                int n;
                while ((n = in.read(buf)) > 0) out.write(buf, 0, n);
                return out.toByteArray();
            } finally {
                in.close();
            }
        } catch (Exception e) {
            return null;
        }
    }

    /** Write a content:// document through the ContentResolver, truncating it. */
    public static boolean writeUri(String uri, byte[] data) {
        Activity a = mSingleton;
        if (a == null || uri == null || data == null) return false;
        try {
            java.io.OutputStream out = a.getContentResolver().openOutputStream(
                    android.net.Uri.parse(uri), "wt");
            if (out == null) return false;
            try {
                out.write(data);
                out.flush();
                return true;
            } finally {
                out.close();
            }
        } catch (Exception e) {
            return false;
        }
    }

    /**
     * Take a persistable read/write grant for a document the user chose. A
     * content:// URI restored from a saved recent list is dead without this.
     */
    public static boolean persistUri(String uri) {
        Activity a = mSingleton;
        if (a == null || uri == null) return false;
        try {
            a.getContentResolver().takePersistableUriPermission(
                    android.net.Uri.parse(uri),
                    Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_GRANT_WRITE_URI_PERMISSION);
            return true;
        } catch (SecurityException e) {
            return false;
        }
    }

    // --- biometrics -------------------------------------------------------

    private static native void nativeBiometricResult(boolean ok);

    /** True when the device has biometric hardware and something enrolled. */
    public static boolean biometricAvailable() {
        Activity a = mSingleton;
        if (a == null || Build.VERSION.SDK_INT < Build.VERSION_CODES.P) {
            return false;
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            BiometricManager bm = a.getSystemService(BiometricManager.class);
            return bm != null
                    && bm.canAuthenticate(BiometricManager.Authenticators.BIOMETRIC_WEAK)
                       == BiometricManager.BIOMETRIC_SUCCESS;
        }
        FingerprintManager fm =
                (FingerprintManager) a.getSystemService(Context.FINGERPRINT_SERVICE);
        return fm != null && fm.isHardwareDetected() && fm.hasEnrolledFingerprints();
    }

    /**
     * Show the biometric prompt. Returns false when it could not be shown.
     *
     * <p>Only success or an ERROR reports a result: {@code onAuthenticationFailed}
     * is a single unrecognised attempt and the prompt stays up, so reporting it
     * would answer "no" while the user is still being asked.
     */
    public static boolean biometricAuthenticate(final String reason) {
        final Activity a = mSingleton;
        if (a == null || Build.VERSION.SDK_INT < Build.VERSION_CODES.P) {
            return false;
        }
        a.runOnUiThread(new Runnable() {
            @Override
            public void run() {
                BiometricPrompt prompt = new BiometricPrompt.Builder(a)
                        .setTitle(reason)
                        .setNegativeButton("Cancel", a.getMainExecutor(),
                                new android.content.DialogInterface.OnClickListener() {
                                    @Override
                                    public void onClick(android.content.DialogInterface d, int which) {
                                        nativeBiometricResult(false);
                                    }
                                })
                        .build();
                prompt.authenticate(new CancellationSignal(), a.getMainExecutor(),
                        new BiometricPrompt.AuthenticationCallback() {
                            @Override
                            public void onAuthenticationSucceeded(BiometricPrompt.AuthenticationResult r) {
                                nativeBiometricResult(true);
                            }

                            @Override
                            public void onAuthenticationError(int code, CharSequence msg) {
                                nativeBiometricResult(false);
                            }
                            // onAuthenticationFailed is deliberately NOT reported:
                            // one unrecognised finger keeps the prompt up.
                        });
            }
        });
        return true;
    }
}
