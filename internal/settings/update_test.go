package settings

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xkrfer/kairo/internal/app"
	"github.com/xkrfer/kairo/internal/i18n"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestParseAndCompareSemver(t *testing.T) {
	v9, ok := parseSemver("v0.0.9")
	if !ok {
		t.Fatal("failed to parse v0.0.9")
	}
	v10, ok := parseSemver("0.0.10")
	if !ok {
		t.Fatal("failed to parse 0.0.10")
	}
	if compareSemver(v10, v9) <= 0 {
		t.Fatalf("expected 0.0.10 > 0.0.9")
	}
	if compareSemver(v9, v9) != 0 {
		t.Fatalf("expected v0.0.9 == v0.0.9")
	}
	for _, bad := range []string{"", "dev", "v01.0.0", "v1.0", "v1.0.0-rc1", "abc"} {
		if _, ok := parseSemver(bad); ok {
			t.Fatalf("unexpectedly parsed invalid semver %q", bad)
		}
	}
}

func TestCheckGitHubUpdateAvailableAndSanitizesURL(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.String() != latestReleaseAPI {
				t.Fatalf("unexpected url: %s", req.URL)
			}
			return jsonResponse(http.StatusOK, `{"tag_name":"v0.1.0","html_url":"https://evil.example/phish"}`), nil
		}),
	}
	info, err := checkGitHubUpdateWithClient(context.Background(), client, latestReleaseAPI, tagsAPI, "0.0.6")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if info.State != UpdateAvailable || info.LatestVersion != "v0.1.0" || info.CurrentVersion != "v0.0.6" {
		t.Fatalf("unexpected info: %+v", info)
	}
	wantURL := "https://github.com/xkrfer/kairo/releases/tag/v0.1.0"
	if info.ReleaseURL != wantURL {
		t.Fatalf("ReleaseURL = %q, want %q", info.ReleaseURL, wantURL)
	}
}

func TestCheckGitHubUpdateUpToDateAndDevBuild(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return jsonResponse(http.StatusOK, `{"tag_name":"v0.0.6","html_url":"https://github.com/xkrfer/kairo/releases/tag/v0.0.6"}`), nil
		}),
	}
	info, err := checkGitHubUpdateWithClient(context.Background(), client, latestReleaseAPI, tagsAPI, "0.0.6")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if info.State != UpdateUpToDate {
		t.Fatalf("state = %v, want UpdateUpToDate", info.State)
	}

	devInfo, err := checkGitHubUpdateWithClient(context.Background(), client, latestReleaseAPI, tagsAPI, "dev")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if devInfo.State != UpdateDevBuild || devInfo.LatestVersion != "v0.0.6" {
		t.Fatalf("devInfo = %+v", devInfo)
	}
}

func TestCheckGitHubUpdateFallsBackToSemverTagsOn404(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.String() {
			case latestReleaseAPI:
				return jsonResponse(http.StatusNotFound, `{"message":"Not Found"}`), nil
			case tagsAPI:
				return jsonResponse(http.StatusOK, `[{"name":"v0.0.9"},{"name":"v0.0.10"},{"name":"beta"}]`), nil
			default:
				t.Fatalf("unexpected url: %s", req.URL)
				return nil, nil
			}
		}),
	}
	info, err := checkGitHubUpdateWithClient(context.Background(), client, latestReleaseAPI, tagsAPI, "0.0.6")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if info.State != UpdateAvailable || info.LatestVersion != "v0.0.10" {
		t.Fatalf("info = %+v", info)
	}
	if info.ReleaseURL != defaultReleasesURL {
		t.Fatalf("ReleaseURL = %q, want %q", info.ReleaseURL, defaultReleasesURL)
	}
}

func TestCheckGitHubUpdateUpstreamError(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return jsonResponse(http.StatusForbidden, `{"message":"API rate limit exceeded"}`), nil
		}),
	}
	info, err := checkGitHubUpdateWithClient(context.Background(), client, latestReleaseAPI, tagsAPI, "0.0.6")
	if err == nil || info.State != UpdateError {
		t.Fatalf("expected error state, got info=%+v err=%v", info, err)
	}
}

func TestAboutUpdateCheckUI(t *testing.T) {
	cfg := app.DefaultConfig()
	cfg.Language = app.LanguageZhCN

	var (
		mu        sync.Mutex
		nextInfo  UpdateInfo
		nextErr   error
		openedURL string
	)
	nextInfo = UpdateInfo{
		State:          UpdateAvailable,
		CurrentVersion: "v0.0.6",
		LatestVersion:  "v0.1.0",
		ReleaseURL:     "https://github.com/xkrfer/kairo/releases/tag/v0.1.0",
	}

	w := newWindowState(cfg, Callbacks{
		AppVersion: func() string { return "0.0.6" },
		CheckUpdate: func(ctx context.Context, currentVersion string) (UpdateInfo, error) {
			mu.Lock()
			defer mu.Unlock()
			return nextInfo, nextErr
		},
		OpenURL: func(raw string) error {
			mu.Lock()
			openedURL = raw
			mu.Unlock()
			return nil
		},
	})
	defer w.Close()

	v := ui.NewTester(w.aboutSection, 600, 520)
	defer v.Close()

	waitState := func(want UpdateState) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if w.updateInfo.Peek().State == want {
				v.Frame()
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for update state %v (got %v)", want, w.updateInfo.Peek().State)
	}

	// 1. Click Check for Updates -> UpdateAvailable + Download button.
	if err := v.Click(w.trNow(i18n.SettingsAboutCheckUpdate)); err != nil {
		t.Fatalf("click check update: %v", err)
	}
	waitState(UpdateAvailable)
	if !v.HasText("发现新版本 v0.1.0") {
		t.Fatalf("missing update available text, got: %v", v.Texts())
	}
	if err := v.Click(w.trNow(i18n.SettingsAboutDownload)); err != nil {
		t.Fatalf("click download: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		got := openedURL
		mu.Unlock()
		if got == nextInfo.ReleaseURL {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	if openedURL != nextInfo.ReleaseURL {
		mu.Unlock()
		t.Fatalf("openedURL = %q, want %q", openedURL, nextInfo.ReleaseURL)
	}
	mu.Unlock()

	// 2. Up-to-date state.
	mu.Lock()
	nextInfo = UpdateInfo{State: UpdateUpToDate, CurrentVersion: "v0.0.6", LatestVersion: "v0.0.6"}
	nextErr = nil
	mu.Unlock()
	if err := v.Click(w.trNow(i18n.SettingsAboutCheckUpdate)); err != nil {
		t.Fatalf("re-check update: %v", err)
	}
	waitState(UpdateUpToDate)
	if !v.HasText("当前已是最新版本（v0.0.6）") {
		t.Fatalf("missing up-to-date text, got: %v", v.Texts())
	}

	// 3. Error state.
	mu.Lock()
	nextInfo = UpdateInfo{}
	nextErr = errors.New("network offline")
	mu.Unlock()
	if err := v.Click(w.trNow(i18n.SettingsAboutCheckUpdate)); err != nil {
		t.Fatalf("re-check error: %v", err)
	}
	waitState(UpdateError)
	if !v.HasText(w.trNow(i18n.SettingsAboutUpdateFailed)) {
		t.Fatalf("missing error text, got: %v", v.Texts())
	}
}
