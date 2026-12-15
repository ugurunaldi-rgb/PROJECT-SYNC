package com.projectsync.app;

import android.content.Context;
import android.content.pm.PackageManager;

/** The app's version name (shown on the setup page and in the user agent). */
final class BuildConfigVersion {
    private BuildConfigVersion() {}

    static String name(Context c) {
        try {
            return c.getPackageManager().getPackageInfo(c.getPackageName(), 0).versionName;
        } catch (PackageManager.NameNotFoundException e) {
            return "1.0";
        }
    }
}
