package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/minio/minio-go/v7"
)

// The newest build of each phone app (mobile/) people can install, as in Albums: release.json,
// changed with every release once the APK is at its address and the TestFlight build is processed.
// An app whose build is older shows a notice on the home page (web/src/lib/components/UpdateCard.svelte)
// that sends people there: the APK on Android, TestFlight on iOS.
//
//go:embed release.json
var releaseJSON []byte

// AppRelease is one app's newest build. Build is what the apps compare with their own (Android's
// versionCode, iOS's CFBundleVersion); Version is what people read.
type AppRelease struct {
	Version string `json:"version"`
	Build   int    `json:"build"`
	// URL is where to get it: the APK itself on Android, the app's page in TestFlight on iOS.
	URL string `json:"url"`
}

// Releases is what GET /api/app/release answers.
type Releases struct {
	Android AppRelease `json:"android"`
	IOS     AppRelease `json:"ios"`
}

// loadReleases reads release.json, or APP_RELEASE (the same JSON) when it's set: a way to see the
// notice on the local stack without a release.
func loadReleases() (Releases, error) {
	raw := releaseJSON
	if s := os.Getenv("APP_RELEASE"); s != "" {
		raw = []byte(s)
	}
	var r Releases
	if err := json.Unmarshal(raw, &r); err != nil {
		return r, fmt.Errorf("release.json: %w", err)
	}
	for name, a := range map[string]AppRelease{"android": r.Android, "ios": r.IOS} {
		if a.Version == "" || a.Build < 1 || !strings.HasPrefix(a.URL, "https://") {
			return r, fmt.Errorf("release.json: %s needs a version, a build and an https url", name)
		}
	}
	return r, nil
}

// handleAppRelease is GET /api/app/release. No session: nothing in it is anyone's.
func (a *App) handleAppRelease(w http.ResponseWriter, r *http.Request) {
	rel, err := loadReleases()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, 200, rel)
}

// The Android app isn't in a store: its APK lives in the bucket, under apps/, by the name it was
// built with. Nothing else is stored or served there.
const appsPrefix = "apps/"

var appFile = regexp.MustCompile(`^Cotinha-[0-9]+\.[0-9]+\.[0-9]+-android\.apk$`)

// handleAppFile is GET /api/app/android/{file}: a 302 to a signed address of the APK in the bucket
// (which isn't public). No session: the notice hands this address to the browser, which has none,
// and the APK is the same for everyone.
func (a *App) handleAppFile(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "file")
	if !appFile.MatchString(name) {
		writeError(w, 404, "Arquivo não encontrado.")
		return
	}
	ctx := r.Context()
	if _, err := a.store.client.StatObject(ctx, a.store.bucket, appsPrefix+name, minio.StatObjectOptions{}); err != nil {
		writeError(w, 404, "Arquivo não encontrado.")
		return
	}
	// The browser downloads it under its own name.
	params := url.Values{"response-content-disposition": {`attachment; filename="` + name + `"`}}
	u, err := a.store.client.PresignedGetObject(ctx, a.store.bucket, appsPrefix+name, time.Hour, params)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, u.String(), http.StatusFound)
}

// runPutApp is `cotinha put-app <Cotinha-x.y.z-android.apk>`: it puts an APK in the bucket, where
// GET /api/app/android/<its name> finds it. It runs on the server, which has the bucket's keys
// (mobile/android/README.md), before release.json names that version.
func runPutApp(log *slog.Logger, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: cotinha put-app <Cotinha-x.y.z-android.apk>")
	}
	path := args[0]
	name := filepath.Base(path)
	if !appFile.MatchString(name) {
		return fmt.Errorf("put-app: %q isn't named Cotinha-x.y.z-android.apk", name)
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx := context.Background()
	store, err := NewStorage(ctx, cfg)
	if err != nil {
		return fmt.Errorf("storage: %w", err)
	}
	if _, err := store.client.FPutObject(ctx, store.bucket, appsPrefix+name, path,
		minio.PutObjectOptions{ContentType: "application/vnd.android.package-archive"}); err != nil {
		return fmt.Errorf("put-app: %w", err)
	}
	info, err := store.client.StatObject(ctx, store.bucket, appsPrefix+name, minio.StatObjectOptions{})
	if err != nil {
		return fmt.Errorf("put-app: stored, but can't be read back: %w", err)
	}
	log.Info("app stored", "key", appsPrefix+name, "bytes", info.Size)
	return nil
}
