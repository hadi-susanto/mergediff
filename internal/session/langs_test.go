package session

import (
	"os"
	"regexp"
	"testing"
)

// TestDetectedLanguagesHaveHighlighters checks every id the detection can
// return has a display name, and so a highlighter, in the frontend
// (frontend/src/langnames.ts; a frontend test ties it to the loaders).
func TestDetectedLanguagesHaveHighlighters(t *testing.T) {
	src, err := os.ReadFile("../../frontend/src/langnames.ts")
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^\s+(\w+): "`).FindAllSubmatch(src, -1) {
		names[string(m[1])] = true
	}
	if len(names) < 10 {
		t.Fatalf("read only %d language names from langnames.ts; did its format change?", len(names))
	}
	ids := []string{"xml", "php", "html"} // first-line detection
	for _, id := range languages {
		ids = append(ids, id)
	}
	for _, id := range interpreters {
		ids = append(ids, id)
	}
	for _, id := range ids {
		if !names[id] {
			t.Errorf("language %q is detected but has no highlighter in langnames.ts", id)
		}
	}
}
