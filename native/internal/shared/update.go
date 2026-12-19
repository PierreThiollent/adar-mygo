package shared

import "regexp"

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
	// not ported
	return 0
}

// UpdatedFrom returns the version Adar was updated from, on the first run after an update ("" when the settings
// were saved by an Adar that did not record its version); ok is false for a new install, the same version again
// or a downgrade.
func UpdatedFrom(lastRunVersion, current string) (from string, ok bool) {
	// not ported
	return "", false
}

// WithoutInstallSection returns release notes without their Install section, for the What's new panel.
func WithoutInstallSection(markdown string) string {
	// not ported
	return ""
}

// ParseAssetDigest reads the lower-case hex SHA-256 of a release API asset digest ("sha256:<hex>").
func ParseAssetDigest(digest string) (string, bool) {
	// not ported
	return "", false
}

// PickAssets chooses the zip and the dmg of this system and CPU architecture among a release's assets (none on
// Windows and Linux, which update from the release page; never an upload still in progress).
func PickAssets(assets []GithubReleaseAsset, arch, platform string) PickedAssets {
	// not ported
	return PickedAssets{}
}

// UpdatesFromReleasePage reports whether an update is had from its release page, having no asset to download.
func UpdatesFromReleasePage(info UpdateInfo) bool {
	// not ported
	return false
}

// IsAllowedDownloadURL reports whether an update may be downloaded from url: GitHub release hosts over https only,
// and loopback http when allowLoopbackHTTP (test feeds).
func IsAllowedDownloadURL(url string, allowLoopbackHTTP bool) bool {
	// not ported
	return false
}

// ReleasePageURL returns the release page to open: htmlURL when it is one of Adar's GitHub release pages, else the
// list of releases.
func ReleasePageURL(htmlURL string) string {
	// not ported
	return ""
}

// BundleMismatch says why an extracted update bundle must not replace the running app ("" when it may): it has to
// be the same app at exactly the advertised version, and newer than the running one.
func BundleMismatch(bundle UpdateBundle, expected ExpectedBundle) string {
	// not ported
	return ""
}
