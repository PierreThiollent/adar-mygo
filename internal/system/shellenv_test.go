package system

import "testing"

func TestDesktopToolPath(t *testing.T) {
	got := DesktopToolPath("/usr/bin:/bin:/usr/local/bin", "/Users/pierre")
	want := "/usr/bin:/bin:/usr/local/bin:/opt/homebrew/bin:/Users/pierre/.local/bin"
	if got != want {
		t.Fatalf("desktop PATH = %q; want %q", got, want)
	}
	if got := DesktopToolPath("/usr/bin", "relative"); got != "/usr/bin:/opt/homebrew/bin:/usr/local/bin" {
		t.Fatalf("a relative home must not add relative executable paths: %q", got)
	}
}
