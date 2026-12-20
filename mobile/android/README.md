# Cotinha for Android

The Capacitor shell's Android app. Its WebView opens the site (`server.url` in `mobile/capacitor.config.ts`), so login, the API and uploads are the site's own. The native code adds what the site can't do in a browser:

- **`Cotinha` plugin** (`CotinhaPlugin.kt`): `info` and `setWidgetData`, the same JS API as on iOS.
- **Widget** "Saldo" (`Widgets.kt`, `BalanceWidget`): a classic `AppWidgetProvider` + `RemoteViews` drawn from the last snapshot.
- **Launcher shortcuts** (`res/xml/shortcuts.xml`): "Nova cotinha", "Adicionar amigo", "Notificações".
- **Predictive back** (`PredictiveBack.kt`, `res/raw/predictive_back.js`): Android's back-to-home animation where the site has nothing to go back to; otherwise a back closes a sheet or goes back in the site.
- **Links**: `cotinha://` and the site's App Links (`autoVerify`, once `ANDROID_CERT_SHA256` lists the signing key). The App plugin hands both to the web as `appUrlOpen`.
- **Push**: `@capacitor/push-notifications` (FCM), channels created at start (`Notifications.kt`). `PushWithoutFirebase` stands in when the build has no `google-services.json`.

**Android 16 is the floor** (`minSdkVersion = 36`, compile and target 37, in `variables.gradle`).

## Build and run

```sh
export JAVA_HOME="/Applications/Android Studio.app/Contents/jbr/Contents/Home" ANDROID_HOME="$HOME/Library/Android/sdk"
cd mobile
CT_APP_URL=http://localhost:5173 npx cap sync android   # or no CT_APP_URL for the live site
cd android && ./gradlew assembleDebug testDebugUnitTest lintDebug
adb install -r app/build/outputs/apk/debug/app-debug.apk
adb reverse tcp:5173 tcp:5173 && adb reverse tcp:8092 tcp:8092   # the emulator reaches the Mac's dev servers
```

- `CT_APP_URL=http://…` makes the CLI allow cleartext (a network security config); a sync without it removes it. **Sync without `CT_APP_URL` before committing.**
- The emulator: give the AVD 4 cores, 4 GB and `hw.gpu.mode=host` (its `config.ini`). With 1 core and the software renderer Android 16+ with Play services hangs at boot ("System UI isn't responding").
- Deep link: `adb shell am start -a android.intent.action.VIEW -d "cotinha://pagar/<id>" com.nelsul.cotinha`.
- The WebView is inspectable in debug builds (chrome://inspect).

## Release

No store: people install the APK, and the app tells them when a newer one exists (`api/release.json`, `GET /api/app/release`, as in Albums).

1. Raise `versionCode` and `versionName` in `app/build.gradle`, sync without `CT_APP_URL`, and build `./gradlew assembleRelease`. It is signed with `keystore.properties` when that file exists, otherwise with this Mac's debug key (as Albums): updates install over each other only when signed with the same key.
2. Put the APK in the bucket from the server, which has the bucket's keys, with the API's `put-app`:

   ```bash
   V=0.1.0   # the version built
   cp app/build/outputs/apk/release/app-release.apk /tmp/Cotinha-$V-android.apk
   scp /tmp/Cotinha-$V-android.apk <server>:/tmp/
   ssh <server> "cd ~/apps/cotinha && docker compose run --rm --no-deps -v /tmp/Cotinha-$V-android.apk:/tmp/Cotinha-$V-android.apk:ro app /app/cotinha put-app /tmp/Cotinha-$V-android.apk && rm /tmp/Cotinha-$V-android.apk"
   curl -sIL https://cotinha.nelsul.com/api/app/android/Cotinha-$V-android.apk | grep -i -E '^HTTP|content-length'   # 302, then 200 and its size
   ```

3. Set `android` in `api/release.json` to that version, build and `https://cotinha.nelsul.com/api/app/android/Cotinha-<version>-android.apk`, and merge (it deploys). Older apps then show "Tem versão nova do Cotinha" with "Baixar".

`keystore.properties` and the keystore are git-ignored. The App Links only verify when the server's `ANDROID_CERT_SHA256` lists the certificate the APK is signed with (`apksigner verify --print-certs <apk>`).

## Push (Firebase)

Not set up yet: Android pushes are off. Create a Firebase project (or add `com.nelsul.cotinha` to an existing one), put its `google-services.json` in `app/` (git-ignored), and set the project's service account JSON as the `FCM_SERVICE_ACCOUNT` secret in the repo's "production" environment. Without the file `info().push` is false and the site never registers.

| Channel id | Name | Importance | Used for |
|---|---|---|---|
| `pagamentos` | Pagamentos | high | Payments to confirm, yours confirmed or refused, compensations; also FCM's default channel |
| `cotinhas` | Cotinhas | default | A cotinha with you, one deleted |
| `amigos` | Amigos | default | Friend requests and acceptances |

## Icon

The launcher icon is the favicon's ring and dot (`web/static/favicon.svg`) as adaptive layers (`icon/foreground.svg`, `icon/background.svg`) plus a one-color vector for themed icons (`drawable/ic_launcher_monochrome.xml`). `icon/render.sh` redraws the PNGs with headless Chrome.
