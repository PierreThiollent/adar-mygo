package shared

import (
	"cmp"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// UpdateRepo is the GitHub repository Adar's releases come from.
const UpdateRepo = "mikelgarciaurbina/adar"

// AppBundleID is the CFBundleIdentifier of release builds (electron-builder.yml appId).
const AppBundleID = "dev.adar.gitclient"

// UpdateDownloadHosts are the hosts GitHub serves release downloads from (browser_download_url and its redirect
// targets).
var UpdateDownloadHosts = []string{"github.com", "objects.githubusercontent.com", "release-assets.githubusercontent.com"}

// UpdateState is where the updater is.
type UpdateState string

// The updater's states.
const (
	UpdateIdle         UpdateState = "idle"
	UpdateChecking     UpdateState = "checking"
	UpdateAvailable    UpdateState = "available"
	UpdateNotAvailable UpdateState = "not-available"
	UpdateDownloading  UpdateState = "downloading"
	UpdateDownloaded   UpdateState = "downloaded"
	UpdateError        UpdateState = "error"
)

// UpdateAsset is a release file to download.
type UpdateAsset struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Size int64  `json:"size"`
	// SHA256 is the lower-case hex SHA-256 from the release API's asset digest ("sha256:<hex>"), when GitHub gives it.
	SHA256 *string `json:"sha256,omitempty"`
}

// GithubReleaseAsset is an asset as GET /repos/{owner}/{repo}/releases/latest returns it.
type GithubReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
	// Digest is "sha256:<hex>" (GitHub computes it on upload; null for assets uploaded before it existed).
	Digest *string `json:"digest,omitempty"`
	// State is "uploaded" once complete ("open" while an upload is in progress); nil when absent.
	State *string `json:"state,omitempty"`
}

// UpdateInfo is a release newer than the running app.
type UpdateInfo struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	ReleaseName    string `json:"releaseName"`
	// Notes are the release notes (Markdown body of the GitHub release).
	Notes string `json:"notes"`
	// ReleaseURL is the web page of the release.
	ReleaseURL  string `json:"releaseUrl"`
	PublishedAt string `json:"publishedAt"`
	// Zip (installed in place, preferred) and DMG (installed by hand) are this CPU architecture's. Always nil on
	// Windows and Linux, which update from the release page.
	Zip *UpdateAsset `json:"zip"`
	DMG *UpdateAsset `json:"dmg"`
}

// UpdateStatus is the updater's state as the UI shows it.
type UpdateStatus struct {
	State          UpdateState `json:"state"`
	CurrentVersion string      `json:"currentVersion"`
	// Info is the latest release when known (available, downloading, downloaded).
	Info *UpdateInfo `json:"info"`
	// Progress is 0–100 while downloading.
	Progress *float64 `json:"progress,omitempty"`
	// CanInstall: "Update & restart" can replace the installed app in place.
	CanInstall bool   `json:"canInstall"`
	Error      string `json:"error,omitempty"`
	// Manual is set on the status that answers a check the user asked for (menu, palette).
	Manual bool `json:"manual,omitempty"`
	// CheckedAt is when it last checked (ms since epoch).
	CheckedAt *int64 `json:"checkedAt,omitempty"`
}

// ManualInstallReason is why "Restart to update" left the update to the user: they cancelled the administrator
// password Adar needs to replace itself in a folder only administrators can change, Adar runs from a read-only
// place (a disk image, or a download macOS runs from a temporary copy until it is moved), or replacing it failed.
type ManualInstallReason string

// The reasons to install by hand.
const (
	ManualInstallCancelled ManualInstallReason = "cancelled"
	ManualInstallReadOnly  ManualInstallReason = "read-only"
	ManualInstallFailed    ManualInstallReason = "failed"
)

// ManualInstall says why and where the user installs an update by hand.
type ManualInstall struct {
	Reason ManualInstallReason `json:"reason"`
	// Folder is the name of the folder that holds Adar ("Applications").
	Folder string `json:"folder"`
	// Error is what went wrong (ManualInstallFailed only).
	Error string `json:"error,omitempty"`
}

// UpdateMethod is the name of a method of UpdateAPI on the invoke channel.
type UpdateMethod string

// The updater's methods on the invoke channel.
const (
	UpdateMethodGetStatus    UpdateMethod = "updateGetStatus"
	UpdateMethodCheck        UpdateMethod = "updateCheck"
	UpdateMethodDownload     UpdateMethod = "updateDownload"
	UpdateMethodInstall      UpdateMethod = "updateInstall"
	UpdateMethodShowDownload UpdateMethod = "updateShowDownload"
	UpdateMethodSkip         UpdateMethod = "updateSkip"
)

// UpdateMethods lists UpdateAPI's methods.
var UpdateMethods = []UpdateMethod{UpdateMethodGetStatus, UpdateMethodCheck, UpdateMethodDownload, UpdateMethodInstall, UpdateMethodShowDownload, UpdateMethodSkip}

// UpdateAPI is the in-app updater (updateGetStatus is UpdateStatus here: no Get prefix).
type UpdateAPI interface {
	UpdateStatus() (UpdateStatus, error)
	// UpdateCheck checks for a release; manual (the user asked) always surfaces the answer, even "up to date", and
	// ignores skipped versions.
	UpdateCheck(manual bool) (UpdateStatus, error)
	UpdateDownload() (UpdateStatus, error)
	// UpdateInstall replaces the app and relaunches (packaged macOS builds; asking for an administrator's password
	// when the app's folder needs one), or opens the downloaded .dmg or the release page otherwise. It returns the
	// reason when the app could not replace itself, so the user can install the download by hand; nil otherwise.
	UpdateInstall() (*ManualInstall, error)
	// UpdateShowDownload shows the downloaded update in the Finder.
	UpdateShowDownload() error
	// UpdateSkip stops notifying about this version.
	UpdateSkip(version string) error
}

// UnrecordedVersion is settings.lastRunVersion of settings saved by an Adar that did not record it (0.7.0 and
// older). It is older than any release, so the first version that records it shows What's new.
const UnrecordedVersion = "0"

// archNames are how asset names spell each CPU architecture (electron-builder: x64 / x86_64 for AppImage / amd64
// for deb).
var archNames = map[string]*regexp.Regexp{
	"x64":   regexp.MustCompile(`(?i)x64|x86_64|amd64|intel`),
	"arm64": regexp.MustCompile(`(?i)arm64|aarch64|apple-silicon`),
}

// osNames are the systems named in asset names. macOS assets name none (Adar-<version>-arm64.zip); Windows and Linux
// ones do.
var osNames = map[string]*regexp.Regexp{
	"darwin": regexp.MustCompile(`(?i)\b(mac|macos|darwin)\b`),
	"win32":  regexp.MustCompile(`(?i)\b(win|windows)\b`),
	"linux":  regexp.MustCompile(`(?i)\blinux\b`),
}

// PickedAssets are the assets pickAssets chose for this system and CPU architecture.
type PickedAssets struct {
	Zip *UpdateAsset `json:"zip"`
	DMG *UpdateAsset `json:"dmg"`
}

// UpdateBundle is what an extracted update bundle says it is (bundleMismatch).
type UpdateBundle struct {
	// ID is the bundle identifier ("" when the bundle names none).
	ID string `json:"id"`
	// Version is the bundle's version ("" when it names none).
	Version string `json:"version"`
}

// ExpectedBundle is what an update bundle must be (bundleMismatch).
type ExpectedBundle struct {
	ID             string `json:"id"`
	Version        string `json:"version"`
	CurrentVersion string `json:"currentVersion"`
}

// CompareVersions orders two versions numerically (a leading v ignored, a prerelease older than its release):
// -1, 0 or 1.
func CompareVersions(a, b string) int {
	x, preA := versionParts(a)
	y, preB := versionParts(b)
	for i := range max(len(x), len(y)) {
		var left, right int
		if i < len(x) {
			left = x[i]
		}
		if i < len(y) {
			right = y[i]
		}
		if left != right {
			return cmp.Compare(left, right)
		}
	}
	if preA == preB {
		return 0
	}
	if preA == "" {
		return 1
	}
	if preB == "" {
		return -1
	}
	return comparePrerelease(preA, preB)
}

var (
	releaseHeading = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	installHeading = regexp.MustCompile(`(?i)^install(ing|ation)?\b`)
	assetDigest    = regexp.MustCompile(`(?i)^sha256:([0-9a-f]{64})$`)
	versionDigit   = regexp.MustCompile(`^\s*\+?\d+`)
	versionChunks  = regexp.MustCompile(`\d+|\D+`)
)

// versionParts reads numeric components separately from a prerelease suffix.
func versionParts(v string) ([]int, string) {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "v") || strings.HasPrefix(v, "V") {
		v = v[1:]
	}
	main, pre, _ := strings.Cut(v, "-")
	pre, _, _ = strings.Cut(pre, "-")
	var nums []int
	for part := range strings.SplitSeq(main, ".") {
		n, _ := strconv.Atoi(strings.TrimSpace(versionDigit.FindString(part)))
		nums = append(nums, n)
	}
	return nums, pre
}

// comparePrerelease orders numeric runs by value rather than lexically.
func comparePrerelease(a, b string) int {
	return slices.CompareFunc(versionChunks.FindAllString(a, -1), versionChunks.FindAllString(b, -1), func(x, y string) int {
		if versionDigit.MatchString(x) && versionDigit.MatchString(y) {
			x, y = strings.TrimLeft(x, "0"), strings.TrimLeft(y, "0")
			if len(x) != len(y) {
				return cmp.Compare(len(x), len(y))
			}
		}
		return strings.Compare(x, y)
	})
}

// updateURL rejects credentials and invalid ports before checking the host.
func updateURL(raw string) (*url.URL, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.User != nil || u.Hostname() == "" {
		return nil, false
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n > 65535 {
			return nil, false
		}
	}
	return u, true
}

// UpdatedFrom returns the version Adar was updated from, on the first run after an update ("" when the settings
// were saved by an Adar that did not record its version); ok is false for a new install, the same version again
// or a downgrade.
func UpdatedFrom(lastRunVersion, current string) (from string, ok bool) {
	if lastRunVersion == "" || CompareVersions(current, lastRunVersion) <= 0 {
		return "", false
	}
	if lastRunVersion == UnrecordedVersion {
		return "", true
	}
	return lastRunVersion, true
}

// WithoutInstallSection returns release notes without their Install section, for the What's new panel.
func WithoutInstallSection(markdown string) string {
	var lines []string
	skip := 0
	for line := range strings.SplitSeq(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(markdown), "\n") {
		if m := releaseHeading.FindStringSubmatch(line); m != nil && (skip == 0 || len(m[1]) <= skip) {
			skip = 0
			if installHeading.MatchString(strings.TrimSpace(m[2])) {
				skip = len(m[1])
			}
		}
		if skip == 0 {
			lines = append(lines, line)
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// ParseAssetDigest reads the lower-case hex SHA-256 of a release API asset digest ("sha256:<hex>").
func ParseAssetDigest(digest string) (string, bool) {
	m := assetDigest.FindStringSubmatch(strings.TrimSpace(digest))
	if m == nil {
		return "", false
	}
	return strings.ToLower(m[1]), true
}

// PickAssets chooses the zip and the dmg of this system and CPU architecture among a release's assets (none on
// Windows and Linux, which update from the release page; never an upload still in progress).
func PickAssets(assets []GithubReleaseAsset, arch, platform string) PickedAssets {
	if platform != "darwin" {
		return PickedAssets{}
	}
	own := archNames[arch]
	if own == nil {
		own = regexp.MustCompile("(?i)" + regexp.QuoteMeta(arch))
	}
	var out PickedAssets
	var zipScore, dmgScore int
	for _, a := range assets {
		if a.State != nil && *a.State != "uploaded" {
			continue
		}
		name := strings.ToLower(a.Name)
		var best **UpdateAsset
		var score *int
		switch {
		case strings.HasSuffix(name, ".zip"):
			best, score = &out.Zip, &zipScore
		case strings.HasSuffix(name, ".dmg"):
			best, score = &out.DMG, &dmgScore
		default:
			continue
		}
		if osNames["linux"].MatchString(name) || osNames["win32"].MatchString(name) {
			continue
		}
		rank := 1
		switch {
		case own.MatchString(name):
			rank = 3
		case strings.Contains(name, "universal"):
			rank = 2
		case archNames["x64"].MatchString(name) || archNames["arm64"].MatchString(name):
			continue
		}
		if rank <= *score {
			continue
		}
		asset := &UpdateAsset{Name: a.Name, URL: a.BrowserDownloadURL, Size: a.Size}
		if a.Digest != nil {
			if digest, ok := ParseAssetDigest(*a.Digest); ok {
				asset.SHA256 = &digest
			}
		}
		*best, *score = asset, rank
	}
	return out
}

// UpdatesFromReleasePage reports whether an update is had from its release page, having no asset to download.
func UpdatesFromReleasePage(info UpdateInfo) bool {
	return info.Zip == nil && info.DMG == nil
}

// IsAllowedDownloadURL reports whether an update may be downloaded from url: GitHub release hosts over https only,
// and loopback http when allowLoopbackHTTP (test feeds).
func IsAllowedDownloadURL(url string, allowLoopbackHTTP bool) bool {
	u, ok := updateURL(url)
	if !ok {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if u.Scheme == "http" {
		return allowLoopbackHTTP && host == "127.0.0.1"
	}
	if u.Scheme != "https" || u.Port() != "" && u.Port() != "443" {
		return false
	}
	if host == "github.com" {
		prefix := "/" + strings.ToLower(UpdateRepo) + "/releases/download/"
		return strings.HasPrefix(strings.ToLower(u.EscapedPath()), prefix) && strings.HasPrefix(strings.ToLower(path.Clean(u.Path)), prefix)
	}
	return slices.Contains(UpdateDownloadHosts, host)
}

// ReleasePageURL returns the release page to open: htmlURL when it is one of Adar's GitHub release pages, else the
// list of releases.
func ReleasePageURL(htmlURL string) string {
	if u, ok := updateURL(htmlURL); ok && strings.EqualFold(u.Hostname(), "github.com") {
		if safe, ok := HTTPSURL(htmlURL); ok {
			return safe
		}
	}
	return "https://github.com/" + UpdateRepo + "/releases"
}

// BundleMismatch says why an extracted update bundle must not replace the running app ("" when it may): it has to
// be the same app at exactly the advertised version, and newer than the running one.
func BundleMismatch(bundle UpdateBundle, expected ExpectedBundle) string {
	switch {
	case bundle.ID != expected.ID:
		return fmt.Sprintf("The update is a different app (%s, expected %s)", bundle.ID, expected.ID)
	case bundle.Version != expected.Version:
		return fmt.Sprintf("The update contains version %s, expected %s", bundle.Version, expected.Version)
	case CompareVersions(bundle.Version, expected.CurrentVersion) <= 0:
		return fmt.Sprintf("Refusing to replace Adar %s with %s (not newer)", expected.CurrentVersion, bundle.Version)
	}
	return ""
}
