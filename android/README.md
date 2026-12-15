# PROJECT SYNC for Android

A thin native app around the customer website (`/app`): same design, same
account and API. Work done in the app or on the website shows up on the
other at once through the server's live event stream (`GET /api/v1/events`).

- First start asks for the server address (e.g. `https://sync.example.com`,
  or `http://192.168.1.20:8080` on the local network for the pilot). Change
  it later in **Hesabım → Sunucu adresini değiştir**.
- Cloud sign-in pages (Microsoft, Google, Dropbox, Box) open in the phone's
  browser, since Google refuses sign-in inside apps' web views. The OAuth
  redirect URI registered with each provider must be reachable from the
  phone, so this needs the server's public HTTPS address.
- `<input type=file>` works (uploads from the phone); downloads go to the Downloads folder.

Build: `gradle -p android assembleRelease` (JDK 17+, Android SDK 36).
CI (`.github/workflows/android.yml`) builds every change and publishes
`ProjectSync.apk` to the `android-latest` release from main. Release signing
uses the `ANDROID_KEYSTORE_B64` (base64 PKCS#12, alias `projectsync`) and
`ANDROID_KEYSTORE_PASSWORD` secrets when present, else a cached debug key.
