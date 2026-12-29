import type { ExpoConfig } from "expo/config";

// FlingSync mobile app (Android + iOS). The API address is fixed at build
// time (APP_API_URL); company servers can be entered on the sign-in screen.
const apiUrl = process.env.APP_API_URL || "https://flingsync.com";
const version = process.env.APP_VERSION || "1.0.0";
const build = Number(process.env.APP_BUILD || "1");

const config: ExpoConfig = {
  name: "FlingSync",
  slug: "project-sync", // the old name stays in the IDs, so installed apps keep updating
  scheme: "flingsync", // the server sends sign-ins back here (api/login_oauth.go)
  version,
  orientation: "portrait",
  icon: "./assets/icon.png",
  userInterfaceStyle: "dark",
  backgroundColor: "#0a1440",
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
    permissions: ["android.permission.POST_NOTIFICATIONS"],
    adaptiveIcon: { foregroundImage: "./assets/adaptive-icon.png", monochromeImage: "./assets/monochrome-icon.png", backgroundColor: "#0a1440" },
    blockedPermissions: ["android.permission.RECORD_AUDIO", "android.permission.SYSTEM_ALERT_WINDOW"],
    predictiveBackGestureEnabled: false,
  },
  web: { favicon: "./assets/favicon.png" },
  plugins: [
    ["expo-splash-screen", { image: "./assets/splash-icon.png", imageWidth: 160, resizeMode: "contain", backgroundColor: "#0a1440" }],
    "expo-secure-store",
    "expo-background-task", // scheduled copies from this phone
    "expo-web-browser",
    "expo-sharing",
    "expo-notifications",
    ["expo-image-picker", { cameraPermission: false, microphonePermission: false }],
    "@react-native-community/datetimepicker",
    ["expo-build-properties", { android: { usesCleartextTraffic: true } }], // company servers on the local network
  ],
  extra: { apiUrl },
};

export default config;
