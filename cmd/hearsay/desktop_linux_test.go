package main

import (
	"os"
	"path/filepath"
	"testing"
)

// fakeDesktop puts stand-ins for the clipboard and key tools first in PATH: the clipboard is
// two files, and Ctrl+V saves what an app would have pasted. The real ydotool would type
// into whatever window is open.
func fakeDesktop(t *testing.T) (dir string) {
	dir = t.TempDir()
	for name, script := range map[string]string{
		"wl-copy":     `[ "$1" = --type ] && m=$2 || m=text/plain; cat >"$D/clip"; echo "$m" >"$D/type"`,
		"wl-paste":    `[ -e "$D/clip" ] || exit 1; [ "$1" = --list-types ] && exec cat "$D/type"; exec cat "$D/clip"`,
		"ydotool":     `[ -e "$D/broken" ] && exit 1; cp "$D/clip" "$D/pasted"; [ ! -e "$D/next" ] || cp "$D/next" "$D/clip"`,
		"notify-send": `echo 1`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nD='"+dir+"'\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	t.Setenv("WAYLAND_DISPLAY", "test")
	t.Setenv("XDG_RUNTIME_DIR", dir)
	return dir
}

func TestPasteAndRestore(t *testing.T) {
	restore := config{InputMode: inputModeRestore}
	for _, c := range []struct {
		name, before, mime    string
		cfg                   config
		broken                bool
		next                  string // copied by something else while pasting
		clip, wantMime, paste string
	}{
		{name: "text", before: "old", mime: "text/plain", cfg: restore, clip: "old", wantMime: "text/plain", paste: "new"},
		{name: "image", before: "\x89PNG\x00\n", mime: "image/png", cfg: restore, clip: "\x89PNG\x00\n", wantMime: "image/png", paste: "new"},
		{name: "files", before: "file:///a", mime: "text/uri-list", cfg: restore, clip: "file:///a", wantMime: "text/uri-list", paste: "new"},
		{name: "nothing", cfg: restore, clip: "new", wantMime: "text/plain", paste: "new"},
		{name: "copied meanwhile", before: "old", mime: "text/plain", cfg: restore, next: "newer", clip: "newer", wantMime: "text/plain", paste: "new"},
		{name: "failed paste", before: "old", mime: "text/plain", cfg: restore, broken: true, clip: "new", wantMime: "text/plain"},
		{name: "default", before: "old", mime: "text/plain", clip: "new", wantMime: "text/plain", paste: "new"},
		{name: "default, failed paste", before: "old", mime: "text/plain", broken: true, clip: "new", wantMime: "text/plain"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := fakeDesktop(t)
			put := func(name, s string) {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			get := func(name string) string {
				b, _ := os.ReadFile(filepath.Join(dir, name))
				return string(b)
			}
			if c.mime != "" {
				put("clip", c.before)
				put("type", c.mime+"\n")
			}
			if c.broken {
				put("broken", "")
			}
			if c.next != "" {
				put("next", c.next)
			}
			a := &app{cfg: c.cfg, paste: true, log: os.Stderr}
			a.deliver("new")
			if got := get("clip"); got != c.clip {
				t.Errorf("clipboard = %q, want %q", got, c.clip)
			}
			if got := get("type"); got != c.wantMime+"\n" {
				t.Errorf("type = %q, want %q", got, c.wantMime)
			}
			if got := get("pasted"); got != c.paste {
				t.Errorf("pasted %q, want %q", got, c.paste)
			}
		})
	}
}

// With no way to type, the text goes to the clipboard instead of getting lost.
func TestTypeFallsBackToClipboard(t *testing.T) {
	dir := fakeDesktop(t)
	os.WriteFile(filepath.Join(dir, "wtype"), []byte("#!/bin/sh\nexit 1\n"), 0o755)
	a := &app{cfg: config{InputMode: inputModeType}, paste: true, log: os.Stderr}
	a.deliver("new")
	if b, _ := os.ReadFile(filepath.Join(dir, "clip")); string(b) != "new" || !a.copied {
		t.Errorf("clipboard = %q, copied = %v", b, a.copied)
	}
}

func TestClipFormat(t *testing.T) {
	for _, c := range []struct {
		types []string
		mime  string
		ok    bool
	}{
		{[]string{"text/html", "image/png"}, "image/png", true},          // an image in a browser
		{[]string{"image/png", "text/plain;charset=utf-8"}, "", true},    // cells in an office program
		{[]string{"text/plain", "text/uri-list"}, "text/uri-list", true}, // files
		{[]string{"TARGETS", "image/bmp"}, "image/bmp", true},
		{[]string{"application/x-own"}, "", false},
	} {
		if mime, ok := clipFormat(c.types); mime != c.mime || ok != c.ok {
			t.Errorf("clipFormat(%q) = %q, %v", c.types, mime, ok)
		}
	}
}
