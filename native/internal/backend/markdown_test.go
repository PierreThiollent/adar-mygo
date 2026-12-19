package backend

import (
	"slices"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

type pickingPlatform struct {
	fakePlatform
	asked *[]PickFileDialog
	pick  string
}

func (p pickingPlatform) PickFile(d PickFileDialog) (string, error) {
	*p.asked = append(*p.asked, d)
	return p.pick, nil
}

func TestTheAPIOfThePreview(t *testing.T) {
	t.Run("picks Markdown files, and only an installed app can become the one they open with", func(t *testing.T) {
		var asked []PickFileDialog
		b := New(Options{UserDataDir: tempDir(t), Platform: pickingPlatform{asked: &asked, pick: "/docs/README.md"}, Emit: func(shared.AdarEvent) {}})
		defer b.Close()
		got, err := b.PickMarkdownFile(shared.PickFileOptions{DefaultPath: "/docs"})
		if err != nil || got != "/docs/README.md" {
			t.Errorf("got %q, %v", got, err)
		}
		if len(asked) != 1 || asked[0].DefaultPath != "/docs" || len(asked[0].Filters) != 1 || asked[0].Filters[0].Name != "Markdown" ||
			!slices.Contains(asked[0].Filters[0].Extensions, "md") || !slices.Contains(asked[0].Filters[0].Extensions, "markdown") {
			t.Errorf("asked %+v", asked)
		}
		// A development build is no installed app.
		if def, err := b.MarkdownDefaultApp(); err != nil || def != nil {
			t.Errorf("default app: %v, %v", def, err)
		}
		expectCode(t, b.SetMarkdownDefaultApp(), shared.CodeInvalidArgument)
	})
}
