package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestReleaseJSON(t *testing.T) {
	// The file that ships: every release edits it, and a broken one would break the endpoint.
	r, err := loadReleases()
	if err != nil {
		t.Fatal(err)
	}
	if !appFile.MatchString(r.Android.URL[strings.LastIndex(r.Android.URL, "/")+1:]) ||
		!strings.HasPrefix(r.Android.URL, "https://cotinha.nelsul.com/api/app/android/") {
		t.Fatalf("android url %q isn't an APK this API serves", r.Android.URL)
	}
	if !strings.HasPrefix(r.IOS.URL, "https://beta.itunes.apple.com/v1/app/") {
		t.Fatalf("ios url %q isn't a TestFlight page", r.IOS.URL)
	}

	// APP_RELEASE replaces it on a local stack; a broken one is refused.
	t.Setenv("APP_RELEASE", `{"android":{"version":"0.2.0","build":2,"url":"https://x.test/a.apk"},"ios":{"version":"0.2.0","build":3,"url":"https://x.test/i"}}`)
	if r, err := loadReleases(); err != nil || r.IOS.Build != 3 {
		t.Fatalf("APP_RELEASE: %+v %v", r, err)
	}
	t.Setenv("APP_RELEASE", `{"android":{"version":"0.2.0","build":0,"url":"http://x.test/a.apk"}}`)
	if _, err := loadReleases(); err == nil {
		t.Fatal("a release without a build or an https url should fail")
	}
}

func TestAppReleaseEndpoints(t *testing.T) {
	a := &App{}
	code, body := appCall(a, "GET", "/api/app/release", "", "")
	var r Releases
	if code != 200 || json.Unmarshal([]byte(body), &r) != nil || r.Android.Build < 1 || r.IOS.Build < 1 {
		t.Fatalf("release: %d %s", code, body)
	}
	// Only an APK by its name: nothing else in the bucket is reachable (checked before the bucket is asked).
	for _, name := range []string{"Cotinha-0.1.0-android.apk.exe", "..%2Fsecret", "Albums-0.1.0-android.apk", "Cotinha-latest-android.apk"} {
		if code, _ := appCall(a, "GET", "/api/app/android/"+name, "", ""); code != 404 {
			t.Errorf("%s: %d", name, code)
		}
	}
}
