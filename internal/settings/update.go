package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	githubRepoPath         = "/xkrfer/kairo"
	defaultReleasesURL     = "https://github.com/xkrfer/kairo/releases"
	latestReleaseAPI       = "https://api.github.com/repos/xkrfer/kairo/releases/latest"
	tagsAPI                = "https://api.github.com/repos/xkrfer/kairo/tags?per_page=20"
	maxUpdateResponseBytes = 256 << 10
)

// UpdateState represents the lifecycle of an About-panel update check.
type UpdateState int

const (
	UpdateIdle UpdateState = iota
	UpdateChecking
	UpdateUpToDate
	UpdateAvailable
	UpdateDevBuild
	UpdateError
)

// UpdateInfo carries the outcome of a version update check.
type UpdateInfo struct {
	State          UpdateState
	CurrentVersion string
	LatestVersion  string
	ReleaseURL     string
}

type githubRelease struct {
	TagName    string `json:"tag_name"`
	HTMLURL    string `json:"html_url"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

type githubTag struct {
	Name string `json:"name"`
}

// CheckGitHubUpdate queries GitHub Releases (falling back to semver tags when
// no published release exists yet) and compares against currentVersion.
func CheckGitHubUpdate(ctx context.Context, currentVersion string) (UpdateInfo, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	return checkGitHubUpdateWithClient(ctx, client, latestReleaseAPI, tagsAPI, currentVersion)
}

func checkGitHubUpdateWithClient(
	ctx context.Context,
	client *http.Client,
	releaseEndpoint string,
	tagsEndpoint string,
	currentVersion string,
) (UpdateInfo, error) {
	currentVersion = strings.TrimSpace(currentVersion)
	if currentVersion == "" {
		currentVersion = "dev"
	}

	latestTag, releaseURL, err := fetchLatestRelease(ctx, client, releaseEndpoint, currentVersion)
	if errors.Is(err, errNoPublishedRelease) {
		latestTag, releaseURL, err = fetchLatestSemverTag(ctx, client, tagsEndpoint, currentVersion)
	}
	if err != nil {
		return UpdateInfo{State: UpdateError, CurrentVersion: currentVersion}, err
	}

	latestVer, ok := parseSemver(latestTag)
	if !ok {
		return UpdateInfo{State: UpdateError, CurrentVersion: currentVersion}, errors.New("update: invalid latest version")
	}
	canonicalLatest := formatSemverTag(latestVer)
	safeURL := sanitizeReleaseURL(releaseURL, canonicalLatest)

	curVer, curOK := parseSemver(currentVersion)
	if !curOK {
		return UpdateInfo{
			State:          UpdateDevBuild,
			CurrentVersion: currentVersion,
			LatestVersion:  canonicalLatest,
			ReleaseURL:     safeURL,
		}, nil
	}
	if compareSemver(latestVer, curVer) > 0 {
		return UpdateInfo{
			State:          UpdateAvailable,
			CurrentVersion: formatSemverTag(curVer),
			LatestVersion:  canonicalLatest,
			ReleaseURL:     safeURL,
		}, nil
	}
	return UpdateInfo{
		State:          UpdateUpToDate,
		CurrentVersion: formatSemverTag(curVer),
		LatestVersion:  canonicalLatest,
		ReleaseURL:     safeURL,
	}, nil
}

var errNoPublishedRelease = errors.New("update: no published release")

func fetchLatestRelease(ctx context.Context, client *http.Client, endpoint, currentVersion string) (string, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", "", errors.New("update: request failed")
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Kairo/"+currentVersion)

	resp, err := client.Do(req)
	if err != nil {
		return "", "", errors.New("update: request failed")
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		return "", "", errNoPublishedRelease
	}
	if resp.StatusCode != http.StatusOK {
		return "", "", errors.New("update: upstream unavailable")
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxUpdateResponseBytes))
	if err != nil {
		return "", "", errors.New("update: read failed")
	}
	var rel githubRelease
	if err := json.Unmarshal(body, &rel); err != nil {
		return "", "", errors.New("update: invalid response")
	}
	if rel.Draft || rel.Prerelease || strings.TrimSpace(rel.TagName) == "" {
		return "", "", errNoPublishedRelease
	}
	return rel.TagName, rel.HTMLURL, nil
}

func fetchLatestSemverTag(ctx context.Context, client *http.Client, endpoint, currentVersion string) (string, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", "", errors.New("update: request failed")
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Kairo/"+currentVersion)

	resp, err := client.Do(req)
	if err != nil {
		return "", "", errors.New("update: request failed")
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", "", errors.New("update: upstream unavailable")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxUpdateResponseBytes))
	if err != nil {
		return "", "", errors.New("update: read failed")
	}
	var tags []githubTag
	if err := json.Unmarshal(body, &tags); err != nil {
		return "", "", errors.New("update: invalid response")
	}
	var (
		best    [3]int
		found   bool
		bestTag string
	)
	for _, t := range tags {
		v, ok := parseSemver(t.Name)
		if !ok {
			continue
		}
		if !found || compareSemver(v, best) > 0 {
			best = v
			bestTag = t.Name
			found = true
		}
	}
	if !found {
		return "", "", errors.New("update: no release found")
	}
	return bestTag, defaultReleasesURL, nil
}

// parseSemver parses strict vX.Y.Z or X.Y.Z release tags (no prerelease/build
// suffixes, no leading zeros on multi-digit components).
func parseSemver(raw string) ([3]int, bool) {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "v") || strings.HasPrefix(s, "V") {
		s = s[1:]
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return [3]int{}, false
	}
	var out [3]int
	for i, p := range parts {
		if p == "" || (len(p) > 1 && p[0] == '0') {
			return [3]int{}, false
		}
		for _, r := range p {
			if r < '0' || r > '9' {
				return [3]int{}, false
			}
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return [3]int{}, false
		}
		out[i] = n
	}
	return out, true
}

func compareSemver(a, b [3]int) int {
	for i := 0; i < 3; i++ {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	return 0
}

func formatSemverTag(v [3]int) string {
	return fmt.Sprintf("v%d.%d.%d", v[0], v[1], v[2])
}

func sanitizeReleaseURL(raw, tag string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err == nil &&
		strings.EqualFold(u.Scheme, "https") &&
		strings.EqualFold(u.Host, "github.com") &&
		strings.HasPrefix(u.Path, githubRepoPath+"/") {
		return u.String()
	}
	if tag != "" {
		return defaultReleasesURL + "/tag/" + url.PathEscape(tag)
	}
	return defaultReleasesURL
}
