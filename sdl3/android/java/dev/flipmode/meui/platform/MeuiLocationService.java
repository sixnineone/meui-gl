package dev.flipmode.meui.platform;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.Service;
import android.content.Context;
import android.content.Intent;
import android.location.Location;
import android.location.LocationListener;
import android.location.LocationManager;
import android.os.Build;
import android.os.Bundle;
import android.os.IBinder;

/**
 * Foreground service for background location. Android requires a visible
 * ongoing notification and the location foreground-service type; the service
 * owns the LocationManager listener so updates continue after the activity is
 * paused.
 */
public class MeuiLocationService extends Service {
    static final String CHANNEL_ID = "meui.location";
    static final int NOTIFICATION_ID = 4714;
    static final String EXTRA_INTERVAL = "interval";
    static final String EXTRA_DISTANCE = "distance";

    private LocationManager manager;
    private LocationListener listener;

    @Override
    public IBinder onBind(Intent intent) { return null; }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        long interval = intent == null ? 1000 : intent.getLongExtra(EXTRA_INTERVAL, 1000);
        float distance = intent == null ? 0 : intent.getFloatExtra(EXTRA_DISTANCE, 0);
        if (Build.VERSION.SDK_INT >= 26) {
            NotificationManager nm =
                    (NotificationManager) getSystemService(Context.NOTIFICATION_SERVICE);
            NotificationChannel ch = new NotificationChannel(
                    CHANNEL_ID, "Location", NotificationManager.IMPORTANCE_LOW);
            nm.createNotificationChannel(ch);
            Notification n = new Notification.Builder(this, CHANNEL_ID)
                    .setContentTitle("Location active")
                    .setContentText("MeUI is using your location")
                    .setSmallIcon(android.R.drawable.ic_menu_mylocation)
                    .setOngoing(true)
                    .build();
            startForeground(NOTIFICATION_ID, n);
        }
        manager = (LocationManager) getSystemService(Context.LOCATION_SERVICE);
        if (manager != null) {
            listener = new LocationListener() {
                @Override public void onLocationChanged(Location l) {
                    MeuiActivity.nativeLocation(l.getLatitude(), l.getLongitude(),
                            l.getAccuracy(), l.getTime());
                }
                @Override public void onStatusChanged(String provider, int status, Bundle extras) {}
                @Override public void onProviderEnabled(String provider) {}
                @Override public void onProviderDisabled(String provider) {}
            };
            for (String provider : manager.getProviders(true)) {
                try {
                    manager.requestLocationUpdates(provider, Math.max(0, interval),
                            Math.max(0, distance), listener, getMainLooper());
                } catch (SecurityException ignored) {
                }
            }
        }
        return START_STICKY;
    }

    @Override
    public void onDestroy() {
        if (manager != null && listener != null) manager.removeUpdates(listener);
        if (Build.VERSION.SDK_INT >= 26) stopForeground(true);
        super.onDestroy();
    }
}
