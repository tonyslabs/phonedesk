package dev.tonyslabs.phonedesk;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;

/** Recibe de la PC la clave del saludo. El manifiesto exige un permiso que solo tiene adb. */
public class KeyReceiver extends BroadcastReceiver {
    @Override
    public void onReceive(Context context, Intent intent) {
        Link.key = String.valueOf(intent.getStringExtra("key"));
    }
}
