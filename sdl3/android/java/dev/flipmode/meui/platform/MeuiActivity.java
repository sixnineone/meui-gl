package dev.flipmode.meui.platform;

import android.app.Activity;
import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.content.Context;
import android.content.Intent;
import android.content.res.Configuration;
import android.hardware.biometrics.BiometricManager;
import android.hardware.biometrics.BiometricPrompt;
import android.hardware.fingerprint.FingerprintManager;
import android.location.Location;
import android.location.LocationManager;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.os.Build;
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
        a.runOnUiThread(new Runnable() {
            @Override
            public void run() {
                a.requestPermissions(new String[] { permission }, REQUEST_CODE);
            }
        });
        return true;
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
        Activity a = mSingleton;
        if (a == null) {
            return false;
        }
        NotificationManager nm =
                (NotificationManager) a.getSystemService(Context.NOTIFICATION_SERVICE);
        if (nm == null || !nm.areNotificationsEnabled()) {
            return false;
        }
        Notification.Builder b;
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            NotificationChannel ch = new NotificationChannel(
                    CHANNEL_ID, "MeUi", NotificationManager.IMPORTANCE_DEFAULT);
            nm.createNotificationChannel(ch);
            b = new Notification.Builder(a, CHANNEL_ID);
        } else {
            b = new Notification.Builder(a);
        }
        b.setContentTitle(title).setContentText(body)
                .setSmallIcon(android.R.drawable.ic_dialog_info);
        try {
            nm.notify(id, b.build());
        } catch (SecurityException e) {
            return false;
        }
        return true;
    }

    // --- location ---------------------------------------------------------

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
