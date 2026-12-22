package main

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestUpdateStatus(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name, available string
		enabled         bool
		last            time.Time
		want            string
	}{
		{name: "explains that a development build cannot update", want: "This build does not update itself."},
		{name: "tells of a release", enabled: true, available: "1.2.0", last: now, want: "Version 1.2.0 is available."},
		{name: "says when nothing was checked", enabled: true, want: "Not checked yet."},
	} {
		t.Run(c.name, func(t *testing.T) { eq(t, "status", updateStatus(c.enabled, c.available, c.last, now), c.want) })
	}
	t.Run("says when it last checked", func(t *testing.T) {
		got := updateStatus(true, "", now.Add(-time.Hour), now)
		if !strings.HasPrefix(got, "Last checked ") {
			t.Errorf("status %q", got)
		}
	})
}

type fakeUpdates struct {
	automatic []bool
	checks    int
	changed   func()
	status    string
}

func (f *fakeUpdates) Status() string            { return f.status }
func (f *fakeUpdates) OnChange(fn func()) func() { f.changed = fn; return func() {} }
func (f *fakeUpdates) SetAutomatic(on bool)      { f.automatic = append(f.automatic, on) }
func (f *fakeUpdates) Check()                    { f.checks++ }

func TestUpdateSettings(t *testing.T) {
	a, _ := newTestApp(t, nil)
	updates := &fakeUpdates{status: "Not checked yet."}
	a.updates = updates
	tt := ui.NewTester(func() { a.view(); a.followUpdateChoice() }, 1440, 1400)
	tt.KeyPress(ui.Cmd, ui.KeyComma)
	tt.Frame()
	tt.Scroll(ui.Point{X: 800, Y: 800}, 0, 4000)
	tt.Frame()
	shot(t, tt, "settings-updates")
	for _, label := range []string{"Check for updates automatically", "Check now"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	if !slices.Equal(updates.automatic, []bool{true, false}) || updates.checks != 1 {
		t.Errorf("automatic %v, %d checks", updates.automatic, updates.checks)
	}
	updates.status = "Version 1.2.0 is available."
	updates.changed()
	tt.Frame()
	if !tt.HasText(updates.status) {
		t.Error("the page does not show the version found")
	}
}

// What mygo.json says must hold for a release: the identifier the app knows itself by, notes for its version, and
// updates signed with both keys.
func TestReleaseConfiguration(t *testing.T) {
	data, err := os.ReadFile("mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Identifier, Version string
		Updates             struct {
			PublicKey  string
			PublicKeys map[string]string
		}
	}
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	eq(t, "identifier", config.Identifier, appIdentifier)
	if config.Updates.PublicKey == "" || config.Updates.PublicKeys["ml-dsa-65"] == "" {
		t.Error("updates must be signed with Ed25519 and ML-DSA-65")
	}
	notes, err := os.ReadFile("CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(notes), "\n## "+config.Version+"\n") {
		t.Errorf("CHANGELOG.md has no section for %s", config.Version)
	}
}
