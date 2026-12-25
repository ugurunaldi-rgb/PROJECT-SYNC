# FlingSync mobile app (Android and iOS)

A separate native app (React Native, Expo SDK 58) for the FlingSync API.
It does not embed the website: it has its own screens and signs in with a
session token (`X-CloudSync-Client: app`, then `Authorization: Bearer`).
Live updates come from `GET /api/v1/events`, so work done on the website
appears in the app at once and the other way round.

Screens: sign in / create account / two-step verification; Files (two sides as
on the website: "From here" on top, "To here" in blue below, and the Move
button where they meet; upload from the phone, download, live transfers); Clouds (connect via the provider's sign-in in the system browser,
reconnect, remove); Syncs (create, run now, pause, delete); Account (password,
sign out, delete account, privacy policy).

## Develop
```
npm ci
npx tsc --noEmit
npx expo start            # needs a development build (native modules)
```

## Configuration
- `APP_API_URL`: production API (default `https://flingsync.com`; a
  repository variable overrides it). Users of a company's own
  server enter its address under "Company server?" on the sign-in screen.
- Google/Microsoft sign-in opens the phone's browser; the server sends it back to
  `flingsync://login` (`scheme` in `app.config.ts`, `appLoginURL` in `api/login_oauth.go`).
- IDs: Android `com.projectsync.app`, iOS `com.projectsync.app` (the
  project's old name; an ID cannot change once the app is in a store).

## Builds (`.github/workflows/mobile.yml`)
- Android: APK + AAB on every change; the APK is published to the
  `android-latest` GitHub release from main. Google Play needs an upload key:
  secrets `ANDROID_KEYSTORE_B64`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS`.
- iOS: unsigned simulator build as a compile check. App Store builds need the
  Apple Developer account (signing certificate, provisioning profile, App
  Store Connect API key); then add an archive + upload step or use EAS.

Store texts, privacy answers and review notes: [store/LISTING.md](store/LISTING.md).
