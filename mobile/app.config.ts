import type { ExpoConfig } from "expo/config";

// PROJECT SYNC mobile app (Android + iOS). The API address is fixed at build
// time (APP_API_URL); company servers can be entered on the sign-in screen.
const apiUrl = process.env.APP_API_URL || "https://app.projectsync.io";
const version = process.env.APP_VERSION || "1.0.0";
const build = Number(process.env.APP_BUILD || "1");

const config: ExpoConfig = {
  name: "PROJECT SYNC",
  slug: "project-sync",
  scheme: "projectsync",
  version,
  orientation: "portrait",
  icon: "./assets/icon.png",
  userInterfaceStyle: "light",
  backgroundColor: "#f6f8fa",
  ios: {
    bundleIdentifier: "com.projectsync.app",
    buildNumber: String(build),
    supportsTablet: true,
    infoPlist: {
      ITSAppUsesNonExemptEncryption: false, // HTTPS only (exempt)
      NSAppTransportSecurity: { NSAllowsLocalNetworking: true }, // company servers on the local network
    },
  },
  android: {
    package: "com.projectsync.app",
    versionCode: build,
    adaptiveIcon: { foregroundImage: "./assets/adaptive-icon.png", monochromeImage: "./assets/monochrome-icon.png", backgroundColor: "#4f46e5" },
    blockedPermissions: ["android.permission.RECORD_AUDIO", "android.permission.SYSTEM_ALERT_WINDOW"],
    predictiveBackGestureEnabled: false,
  },
  web: { favicon: "./assets/favicon.png" },
  plugins: [
    ["expo-splash-screen", { image: "./assets/splash-icon.png", imageWidth: 160, resizeMode: "contain", backgroundColor: "#ffffff" }],
    "expo-secure-store",
    "expo-web-browser",
    "expo-sharing",
    ["expo-build-properties", { android: { usesCleartextTraffic: true } }], // company servers on the local network
  ],
  extra: { apiUrl },
};

export default config;
