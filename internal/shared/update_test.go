package shared

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	for _, c := range []struct {
		name, a, b string
		want       int
	}{
		{"orders numerically", "0.2.0", "0.1.9", 1},
		{"orders numerically", "1.2.10", "1.2.9", 1},
		{"orders numerically", "v1.0.0", "1.0.0", 0},
		{"orders numerically", "1.0", "1.0.1", -1},
		{"treats prereleases as older than the release", "1.0.0", "1.0.0-beta.1", 1},
		{"treats prereleases as older than the release", "1.0.0-beta.2", "1.0.0-beta.10", -1},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := CompareVersions(c.a, c.b); got != c.want {
				t.Errorf("CompareVersions(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
			}
		})
	}
}

func updateAsset(name string) GithubReleaseAsset {
	return GithubReleaseAsset{Name: name, BrowserDownloadURL: "https://x/" + name, Size: 1}
}

func updatePicked(name string) *UpdateAsset {
	return &UpdateAsset{Name: name, URL: "https://x/" + name, Size: 1}
}

func updateZipName(p PickedAssets) string {
	if p.Zip == nil {
		return ""
	}
	return p.Zip.Name
}

func TestPickAssets(t *testing.T) {
	assets := []GithubReleaseAsset{
		updateAsset("Adar-0.2.0-arm64.dmg"),
		updateAsset("Adar-0.2.0-arm64.dmg.blockmap"),
		updateAsset("Adar-0.2.0-x64.dmg"),
		updateAsset("Adar-0.2.0-arm64.zip"),
		updateAsset("Adar-0.2.0-x64.zip"),
	}
	// What release.yml publishes: macOS by architecture alone, Windows and Linux with the system in the name.
	release := []GithubReleaseAsset{
		updateAsset("Adar-0.6.0-arm64.dmg"),
		updateAsset("Adar-0.6.0-arm64.zip"),
		updateAsset("Adar-0.6.0-win-x64.exe"),
		updateAsset("Adar-0.6.0-linux-x86_64.AppImage"),
		updateAsset("Adar-0.6.0-linux-amd64.deb"),
	}
	none := PickedAssets{}

	t.Run("prefers the matching architecture", func(t *testing.T) {
		want := PickedAssets{Zip: updatePicked("Adar-0.2.0-arm64.zip"), DMG: updatePicked("Adar-0.2.0-arm64.dmg")}
		if got := PickAssets(assets, "arm64", "darwin"); !reflect.DeepEqual(got, want) {
			t.Errorf("arm64: got %+v, want %+v", got, want)
		}
		if got := updateZipName(PickAssets(assets, "x64", "darwin")); got != "Adar-0.2.0-x64.zip" {
			t.Errorf("x64 zip = %q", got)
		}
	})

	t.Run("never picks the other architecture", func(t *testing.T) {
		if got := PickAssets([]GithubReleaseAsset{updateAsset("Adar-0.2.0-x64.zip")}, "arm64", "darwin"); got.Zip != nil {
			t.Errorf("x64 zip for arm64: %+v", got.Zip)
		}
		if got := PickAssets([]GithubReleaseAsset{updateAsset("Adar-0.2.0-x86_64.zip"), updateAsset("Adar-0.2.0-amd64.dmg")}, "arm64", "darwin"); !reflect.DeepEqual(got, none) {
			t.Errorf("x86_64 and amd64 for arm64: %+v", got)
		}
		if got := PickAssets([]GithubReleaseAsset{updateAsset("Adar-0.2.0-aarch64.zip")}, "x64", "darwin"); got.Zip != nil {
			t.Errorf("aarch64 zip for x64: %+v", got.Zip)
		}
		if got := updateZipName(PickAssets([]GithubReleaseAsset{updateAsset("Adar-0.2.0-universal.zip")}, "arm64", "darwin")); got != "Adar-0.2.0-universal.zip" {
			t.Errorf("universal zip = %q", got)
		}
	})

	t.Run("never picks an asset of another system", func(t *testing.T) {
		want := PickedAssets{Zip: updatePicked("Adar-0.6.0-arm64.zip"), DMG: updatePicked("Adar-0.6.0-arm64.dmg")}
		if got := PickAssets(release, "arm64", "darwin"); !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v, want %+v", got, want)
		}
		for _, name := range []string{"Adar-0.6.0-linux-arm64.zip", "Adar-0.6.0-win-arm64.zip", "Adar-0.6.0-windows-arm64.dmg"} {
			if got := PickAssets([]GithubReleaseAsset{updateAsset(name)}, "arm64", "darwin"); !reflect.DeepEqual(got, none) {
				t.Errorf("%s for macOS: %+v", name, got)
			}
		}
		if got := updateZipName(PickAssets([]GithubReleaseAsset{updateAsset("Adar-0.6.0-darwin-arm64.zip")}, "arm64", "darwin")); got != "Adar-0.6.0-darwin-arm64.zip" {
			t.Errorf("darwin zip = %q", got)
		}
	})

	t.Run("gives Windows and Linux nothing to download (they update from the release page)", func(t *testing.T) {
		for _, platform := range []string{"win32", "linux"} {
			for _, arch := range []string{"x64", "arm64"} {
				if got := PickAssets(release, arch, platform); !reflect.DeepEqual(got, none) {
					t.Errorf("%s %s: %+v", platform, arch, got)
				}
			}
		}
	})

	t.Run("sends to the release page only when there is no asset", func(t *testing.T) {
		info := func(zip, dmg bool) UpdateInfo {
			i := UpdateInfo{CurrentVersion: "0.5.1", LatestVersion: "0.6.0", ReleaseName: "Adar 0.6.0",
				ReleaseURL: "https://github.com/mikelgarciaurbina/adar/releases/tag/v0.6.0"}
			if zip {
				i.Zip = &UpdateAsset{Name: "a.zip", URL: "https://x/a.zip", Size: 1}
			}
			if dmg {
				i.DMG = &UpdateAsset{Name: "a.dmg", URL: "https://x/a.dmg", Size: 1}
			}
			return i
		}
		for _, c := range []struct{ zip, dmg, want bool }{{false, false, true}, {true, false, false}, {false, true, false}} {
			if got := UpdatesFromReleasePage(info(c.zip, c.dmg)); got != c.want {
				t.Errorf("zip %v, dmg %v: got %v, want %v", c.zip, c.dmg, got, c.want)
			}
		}
	})
}

func TestUpdateVerificationHelpers(t *testing.T) {
	hex := strings.Repeat("ab", 32)
	str := func(s string) *string { return &s }

	t.Run("reads the SHA-256 from the release API asset digest", func(t *testing.T) {
		if got, ok := ParseAssetDigest("sha256:" + strings.ToUpper(hex)); !ok || got != hex {
			t.Errorf("upper-case digest: %q, %v", got, ok)
		}
		for _, bad := range []string{"", "sha512:" + strings.Repeat("a", 128), "sha256:abc"} {
			if got, ok := ParseAssetDigest(bad); ok {
				t.Errorf("ParseAssetDigest(%q) = %q, want refused", bad, got)
			}
		}
		picked := PickAssets([]GithubReleaseAsset{
			{Name: "Adar-1.0.0-arm64.zip", BrowserDownloadURL: "https://x/a.zip", Size: 5, Digest: str("sha256:" + hex), State: str("uploaded")},
			{Name: "Adar-1.0.0-arm64.dmg", BrowserDownloadURL: "https://x/a.dmg", Size: 7},
		}, "arm64", "darwin")
		if want := (&UpdateAsset{Name: "Adar-1.0.0-arm64.zip", URL: "https://x/a.zip", Size: 5, SHA256: &hex}); !reflect.DeepEqual(picked.Zip, want) {
			t.Errorf("zip = %+v, want %+v", picked.Zip, want)
		}
		if want := (&UpdateAsset{Name: "Adar-1.0.0-arm64.dmg", URL: "https://x/a.dmg", Size: 7}); !reflect.DeepEqual(picked.DMG, want) {
			t.Errorf("dmg = %+v, want %+v", picked.DMG, want)
		}
		// An upload still in progress is never offered.
		open := []GithubReleaseAsset{{Name: "Adar-1.0.0-arm64.zip", BrowserDownloadURL: "https://x/a.zip", Size: 5, State: str("open")}}
		if got := PickAssets(open, "arm64", "darwin"); got.Zip != nil {
			t.Errorf("an open upload was picked: %+v", got.Zip)
		}
	})

	t.Run("downloads only from GitHub release hosts over https (loopback http only for test feeds)", func(t *testing.T) {
		for _, c := range []struct {
			url      string
			loopback bool
			want     bool
		}{
			{"https://github.com/mikelgarciaurbina/adar/releases/download/v1.0.0/Adar-1.0.0-arm64.zip", false, true},
			{"https://release-assets.githubusercontent.com/github-production-release-asset/1/2?sp=r", false, true},
			{"https://objects.githubusercontent.com/x", false, true},
			{"https://github.com/someone/else/releases/download/v1/Adar.zip", false, false},
			{"http://github.com/mikelgarciaurbina/adar/releases/download/v1/a.zip", false, false},
			{"https://github.com.evil.example/mikelgarciaurbina/adar/releases/download/v1/a.zip", false, false},
			{"https://raw.githubusercontent.com/x/y/main/Adar.zip", false, false},
			{"https://user:pw@objects.githubusercontent.com/x", false, false},
			{"https://objects.githubusercontent.com:8443/x", false, false},
			{"file:///tmp/Adar.zip", false, false},
			{"not a url", false, false},
			{"http://127.0.0.1:58999/Adar.zip", false, false},
			{"http://127.0.0.1:58999/Adar.zip", true, true},
			{"http://localhost:58999/Adar.zip", true, false},
		} {
			if got := IsAllowedDownloadURL(c.url, c.loopback); got != c.want {
				t.Errorf("IsAllowedDownloadURL(%q, %v) = %v, want %v", c.url, c.loopback, got, c.want)
			}
		}
	})

	t.Run("opens only GitHub release pages", func(t *testing.T) {
		const list = "https://github.com/mikelgarciaurbina/adar/releases"
		for in, want := range map[string]string{
			"https://github.com/mikelgarciaurbina/adar/releases/tag/v1.0.0": "https://github.com/mikelgarciaurbina/adar/releases/tag/v1.0.0",
			"file:///Applications/Calculator.app":                           list,
			"https://example.invalid":                                       list,
			"":                                                              list,
		} {
			if got := ReleasePageURL(in); got != want {
				t.Errorf("ReleasePageURL(%q) = %q, want %q", in, got, want)
			}
		}
	})

	t.Run("accepts only the same app at the advertised, newer version", func(t *testing.T) {
		expected := ExpectedBundle{ID: "dev.adar.gitclient", Version: "0.3.0", CurrentVersion: "0.2.0"}
		older := func(v string) ExpectedBundle { e := expected; e.Version = v; return e }
		if got := BundleMismatch(UpdateBundle{ID: "dev.adar.gitclient", Version: "0.3.0"}, expected); got != "" {
			t.Errorf("the right bundle was refused: %q", got)
		}
		for _, c := range []struct {
			bundle   UpdateBundle
			expected ExpectedBundle
			want     string
		}{
			{UpdateBundle{ID: "com.evil.app", Version: "0.3.0"}, expected, `different app`},
			{UpdateBundle{Version: "0.3.0"}, expected, `different app`},
			{UpdateBundle{ID: "dev.adar.gitclient", Version: "0.2.5"}, expected, `expected 0\.3\.0`},
			// A feed advertising an older version as "latest" cannot downgrade the app.
			{UpdateBundle{ID: "dev.adar.gitclient", Version: "0.1.0"}, older("0.1.0"), `not newer`},
			{UpdateBundle{ID: "dev.adar.gitclient", Version: "0.2.0"}, older("0.2.0"), `not newer`},
		} {
			if got := BundleMismatch(c.bundle, c.expected); !regexp.MustCompile(c.want).MatchString(got) {
				t.Errorf("BundleMismatch(%+v) = %q, want it to match %s", c.bundle, got, c.want)
			}
		}
	})
}

func TestWhatsNew(t *testing.T) {
	t.Run("shows once, on the first run after an update", func(t *testing.T) {
		for _, c := range []struct {
			last, current, want string
			ok                  bool
		}{
			{"0.7.0", "0.8.0", "0.7.0", true},
			{"0.7.0", "0.7.1", "0.7.0", true},
			// Settings saved by an Adar that did not record its version.
			{UnrecordedVersion, "0.8.0", "", true},
			// A new install, the same version again and a downgrade.
			{"", "0.8.0", "", false},
			{"0.8.0", "0.8.0", "", false},
			{"0.9.0", "0.8.0", "", false},
		} {
			if got, ok := UpdatedFrom(c.last, c.current); got != c.want || ok != c.ok {
				t.Errorf("UpdatedFrom(%q, %q) = %q, %v; want %q, %v", c.last, c.current, got, ok, c.want, c.ok)
			}
		}
	})

	t.Run("leaves the Install section out of the release notes", func(t *testing.T) {
		notes := "### New\n- **Thing.** Text\n\n### Install\n**macOS**: download it\n#### Details\nmore\n\n### Fixed\n- Bug\n"
		for in, want := range map[string]string{
			notes:                                  "### New\n- **Thing.** Text\n\n### Fixed\n- Bug",
			"## Installation\r\nsteps\r\n":         "",
			"### Installer\n- A smaller installer": "### Installer\n- A smaller installer",
		} {
			if got := WithoutInstallSection(in); got != want {
				t.Errorf("WithoutInstallSection(%q) = %q, want %q", in, got, want)
			}
		}
	})
}
