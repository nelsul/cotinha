# Cotinha apps (iOS and Android)

A Capacitor 9 shell around the live site, the same base as Games Night's apps. The WebView opens https://cotinha.nelsul.com (`server.url`), so login, `/api` and uploads are the site's own, and every site deploy reaches the apps at once. Native code adds only what a browser can't do: pushes, a balance widget, shortcuts, links that open the app, haptics, the system share sheet and clipboard, and other sites over the app in the system browser sheet.

**Recent systems only: iOS 26 and Android 16.** Older phones use the site, which does everything the app does.

The site finds out it runs in the app with `Capacitor.isNativePlatform()` and calls the native side only there (`web/src/lib/native.ts`, `web/src/lib/app-shell.ts`).

| Path | What |
|---|---|
| `capacitor.config.ts` | App id, `server.url` (`CT_APP_URL` overrides it), the offline page, plugin settings |
| `offline.html` | The page shown with no connection. Every sync writes it into `www/` (git-ignored) with the site's address inside |
| `ios/project.yml` | The iOS project, for XcodeGen. `App.xcodeproj` is generated and not in git |
| `ios/App/App/` | The app: SwiftUI entry, `AppDelegate`, `BridgeViewController` (in `CapacitorView.swift`), `CotinhaPlugin.swift`, quick actions (`SceneDelegate`, `AppPages`) |
| `ios/CotinhaWidgets/` | The widget extension: "Saldo" |
| `ios/Shared/` | Compiled into the app and the extension: the widget snapshot (`WidgetData`) |
| `ios/AppTests/` | Tests of the snapshot's Swift side, money formatting, quick actions and the navigation filter |
| `ios/icon/render.sh`, `android/icon/render.sh` | Redraw the icons from the favicon's ring and dot |
| `android/` | The Android app (Gradle): `android/README.md` |

## Run it against the local site

Start the local stack first (root `AGENTS.md` › Test locally first): the API, `npm run dev` in `web/` (http://localhost:5173) and the dev accounts service (8092). Then, once: `brew install xcodegen` and `cd mobile && npm ci`.

`CT_APP_URL` points a dev build at another site; without it the app opens production. It is read at sync time and baked into the build, so **sync again without it before committing or releasing**.

### iOS

```bash
cd mobile/ios/App && xcodegen generate     # after pulling, or after changing ios/project.yml
cd ../.. && CT_APP_URL=http://localhost:5173 npx cap sync ios
cd ios/App && xcodebuild -project App.xcodeproj -scheme App -destination 'generic/platform=iOS Simulator' build
```

- Generate the project before `cap sync ios`: the CLI reads the deployment target from `App.xcodeproj`.
- Simulator builds need no team; they are signed ad hoc with the entitlements, so the App Group, the widget and a real APNs sandbox push token all work.
- Sign in with the site's own login (codes in `docker compose -f accounts.dev.yml logs accounts`).
- **Push:** `xcrun simctl push booted com.nelsul.cotinha payload.json` with the server's shape: `{"aps": {"alert": {"title": "Pagamento para conferir", "body": "Davi diz que te pagou R$ 30,00. Toque para conferir."}, "sound": "default", "thread-id": "pagamentos", "badge": 3}, "path": "/pagamento/<id>"}`. A tap opens `path`.
- **Links:** `xcrun simctl openurl booted cotinha://pagar/<id>`. Universal links (`https://cotinha.nelsul.com/pagamento/…`) need the site's `apple-app-site-association` (`APPLE_TEAM_ID`) and a signed build.
- **Tests:** `xcodebuild test -project App.xcodeproj -scheme App -destination 'platform=iOS Simulator,name=<a simulator>'`.

### Android

`android/README.md` › Build and run.

## The native side's API

The local plugin `Cotinha`, the same on both platforms (web: `registerPlugin('Cotinha')`):

```ts
info(): Promise<{ platform: 'ios' | 'android'; version: string; build: string; push: boolean; sandbox: boolean }>;
setWidgetData(options: { data: WidgetData }): Promise<void>;  // saves the snapshot, redraws the widget, sets the iOS badge
```

```jsonc
// WidgetData, from GET /api/me/widget (api/apps.go)
{ "updated_at": "2026-12-20T15:04:05Z", "to_receive_cents": 9000, "to_pay_cents": 3800, "to_confirm": 1,
  "people": [{ "id": "uuid", "name": "Davi", "net_cents": 3000 }],  // the 3 biggest balances; negative: I owe them
  "unread": 3 }                                                     // the icon's badge
```

The site refreshes it when the app opens, goes to the background and comes back, when a push arrives, and after creating a cotinha, paying, confirming or reading the notifications. Signing out empties it.

The phone's push token goes to `POST /api/me/devices {token, platform, app, sandbox}` and leaves on sign-out (`DELETE /api/me/devices/{token}`). From then on, that person's notifications are pushed by Cotinha itself (`api/pushes.go`), with the unread count as the badge, and no longer through Games Night.

## Behavior worth knowing

- **Notifications are asked for in the site's own words first** (`web/src/lib/notify-ask.svelte.ts`): on the home page, "Avisar quando te pagarem?", and only after "Ativar avisos" does the system ask. "Agora não" waits a month. Android asks only when the build has Firebase (`info().push`).
- **The widget** ("Saldo"): the overall balance, a "N para conferir" tag, and on the medium size the three biggest balances, each opening `/pagar/<id>`. On iOS the amounts and names are privacy sensitive: a locked phone shows them redacted. Lock screen: rectangular and inline sizes.
- **Shortcuts** (long-press the icon): "Nova cotinha", "Adicionar amigo", "Notificações", on both platforms. On iOS they wait for the web view when they launched the app (`AppPages`).
- **Links that open the app:** `cotinha://<path>` and, once the site serves its link files, `https://cotinha.nelsul.com/{add,cotinha,pagamento,pagar}/…`, `/nova` and `/notificacoes` (a friend's QR code opens the app).
- **Back:** iOS's swipe from the left edge and Android's back button close an open sheet first, then go back in the site's history; never back past the first page.
- **The launch screen** stays until the site has drawn its first page (`siteShown`), at most 5 s.
- **A new version** (as in Albums): `GET /api/app/release` (`api/release.json`) says the newest build of each app, and an app with an older build shows "Tem versão nova do Cotinha" at the top of the home page (`web/src/lib/components/UpdateCard.svelte`). Android: "Baixar" hands the APK's address to the browser. iOS: "Abrir TestFlight" opens TestFlight, or its web page when the phone doesn't have it. "Depois" hides it until the app opens again. To see it locally, start the API with a higher build in `APP_RELEASE` (the same JSON).

## Releasing

Raise the version and build in both apps (`ios/project.yml` `MARKETING_VERSION` and `CURRENT_PROJECT_VERSION`; `android/app/build.gradle` `versionName` and `versionCode`), sync without `CT_APP_URL`, then:

### iOS (TestFlight)

The owner's TestFlight notes have the details (the same steps as Albums and Games Night). App Store Connect app "Cotinha by Nelsul", internal group "Amigos" with automatic distribution. 0.1.0 (1) is the first build.

```bash
npx cap sync ios && cd ios/App && xcodegen generate
xcodebuild archive -project App.xcodeproj -scheme App -configuration Release \
  -destination 'generic/platform=iOS' -archivePath ../build/tf/App.xcarchive \
  -allowProvisioningUpdates DEVELOPMENT_TEAM=<TEAM_ID>
xcodebuild -exportArchive -archivePath ../build/tf/App.xcarchive \
  -exportOptionsPlist ../Config/ExportOptions.plist -exportPath ../build/tf/export -allowProvisioningUpdates
```

Once the build is processed, set `ios` in `api/release.json` to its version and build, and merge.

### Android (APK)

`android/README.md` › Release.

### Server settings

In the repo's "production" environment: `APNS_KEY`, `APNS_KEY_ID` and `APNS_TEAM_ID` (the team's APNs key, the same one Games Night and Albums use) turn iOS pushes on; `APPLE_TEAM_ID` (a variable) serves the universal links file. Still missing: `FCM_SERVICE_ACCOUNT` (Android pushes) and `ANDROID_CERT_SHA256` (App Links), both waiting for Firebase and a real Android release key.
