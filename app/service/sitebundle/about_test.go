package sitebundle

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOptionalAbout(t *testing.T) {
	m := Manager{dir: t.TempDir()}
	d := strings.Repeat("a", 64)
	dir := filepath.Join(m.dir, d, "assets")
	if err := os.MkdirAll(dir, 0750); err != nil {
		t.Fatal(err)
	}
	if m.about(d) != nil {
		t.Fatal("old package should not need metadata")
	}
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("cover.png", "broken")
	write("about.json", `{"format":1,"author":"Demo","cover":"assets/cover.png","links":{"docs":"https://example.org/docs","source":"javascript:bad","homepage":"http://example.org","demo":"https://example.org@other.test"},"slots":{"sidebar":{"mobile":"assets/../cover.png","desktop":"assets/test.svg"}}}`)
	a := m.about(d)
	if a == nil || !a.Invalid || a.Author != "Demo" || a.Cover != "" || a.Links["docs"] != "https://example.org/docs" || a.Links["source"] != "" || a.Links["homepage"] != "" || a.Links["demo"] != "" || a.Slots["sidebar"].Mobile != "" || a.Slots["sidebar"].Desktop != "" {
		t.Fatalf("unsafe metadata: %+v", a)
	}
	for _, raw := range []string{"{", `{"format":2}`, strings.Repeat(" ", 32768) + `{"format":1}`} {
		write("about.json", raw)
		if !m.about(d).Invalid {
			t.Fatal("invalid metadata accepted")
		}
	}
}
