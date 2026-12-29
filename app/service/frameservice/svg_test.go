package frameservice

import (
	"strings"
	"testing"
)

func TestFrameSVG(t *testing.T) {
	const start = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128">`
	const end = "</svg>"
	for _, body := range []string{
		`<rect width="128" height="128"/>`,
		`<defs><circle id="dot" r="12"/></defs><use href="#dot"/>`,
		`<style>@keyframes pulse{to{opacity:0}}</style><circle style="animation:pulse 1s" fill="url(#glow)"/>`,
	} {
		if !validSVG(start + body + end) {
			t.Errorf("rejected %s", body)
		}
	}
	for _, body := range []string{
		`<script/>`, `<foreignObject/>`, `<path onclick="run()"/>`, `<use href="https://example.org/icon.svg"/>`,
		`<style>@import "theme.css";</style>`, `<path fill="url(https://example.org/icon.svg)"/>`,
		`<animate attributeName="href"/>`, `<g>`, `<!DOCTYPE svg>`, strings.Repeat(" ", 256<<10),
	} {
		if validSVG(start + body + end) {
			t.Errorf("accepted invalid input (%d bytes)", len(body))
		}
	}
	if validSVG(strings.Replace(start, "viewBox", `width="80" height="60" viewBox`, 1) + end) {
		t.Error("non-square viewport with square viewBox")
	}
	if !validSVG(strings.Replace(start, "viewBox", `width="64px" height="64px" viewBox`, 1) + end) {
		t.Error("valid scaled viewport")
	}
	if validSVG(strings.Replace(start, "128 128", "128 100", 1) + end) {
		t.Error("non-square viewBox")
	}
}
