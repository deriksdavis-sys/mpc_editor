package web

import (
	"os"
	"regexp"
	"testing"
)

// Low-vision mode scales the whole UI from one variable (--ui-scale), so no
// font size in the main stylesheet may be a bare pixel value.
func TestNoUnscaledFontSizes(t *testing.T) {
	css, err := os.ReadFile("static/css/style.css")
	if err != nil {
		t.Fatal(err)
	}
	bare := regexp.MustCompile(`font-size:\s*[0-9.]+px\s*;`)
	if m := bare.FindAll(css, -1); len(m) > 0 {
		t.Fatalf("%d unscaled font sizes, first: %s", len(m), m[0])
	}
}
