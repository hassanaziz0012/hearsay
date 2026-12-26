package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

// firstTool returns the first of the commands that is installed.
func firstTool(cmds ...[]string) []string {
	for _, c := range cmds {
		if _, err := exec.LookPath(c[0]); err == nil {
			return c
		}
	}
	return nil
}

func copyText(text string) error { return setClipboard(clip{data: []byte(text)}) }

func setClipboard(v clip) error {
	wl := []string{"wl-copy"}
	x := [][]string{{"xclip", "-selection", "clipboard"}, {"xsel", "--clipboard", "--input"}}
	var c []string
	if wayland() {
		c = firstTool(append([][]string{wl}, x...)...)
	} else {
		c = firstTool(append(x, wl)...)
	}
	if c == nil {
		return errors.New("no clipboard tool (install wl-clipboard, xclip or xsel)")
	}
	if v.mime != "" {
		switch c[0] {
		case "wl-copy":
			c = append(c, "--type", v.mime)
		case "xclip":
			c = append(c, "-t", v.mime)
		}
	}
	// These fork to keep serving the clipboard, so their output must not be a pipe we'd
	// wait on (nil stdout/stderr is /dev/null).
	cmd := exec.Command(c[0], c[1:]...)
	cmd.Stdin = bytes.NewReader(v.data)
	return cmd.Run()
}

// sendPaste presses Ctrl+V in the focused window.
func sendPaste() error {
	ydotool := []string{"ydotool", "key", "29:1", "47:1", "47:0", "29:0"} // KEY_LEFTCTRL, KEY_V
	wtype := []string{"wtype", "-M", "ctrl", "v", "-m", "ctrl"}
	xdotool := []string{"xdotool", "key", "--clearmodifiers", "ctrl+v"}
	var c []string
	if wayland() {
		c = firstTool(ydotool, wtype)
	} else {
		c = firstTool(xdotool, ydotool)
	}
	if c == nil {
		return errors.New("no key sender (install ydotool, wtype or xdotool)")
	}
	return exec.Command(c[0], c[1:]...).Run()
}

// clip is what was on the clipboard, in one of the formats it was offered in.
type clip struct {
	mime string // "": plain text
	data []byte
}

// clipOutput runs a command that reads the clipboard. The program that owns the clipboard
// answers it, so one that hangs must not hold up a dictation.
func clipOutput(c ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, c[0], c[1:]...).Output()
}

// clipFormat picks the format to keep from those the clipboard is offered in: copied files,
// else text, else an image. Files come with their names as text, and office programs offer
// a picture of copied text, hence the order. ok is false if there's none of these.
func clipFormat(types []string) (mime string, ok bool) {
	for _, t := range []string{"x-special/gnome-copied-files", "text/uri-list"} {
		if slices.Contains(types, t) {
			return t, true
		}
	}
	for _, t := range types {
		if t == "UTF8_STRING" || t == "STRING" || t == "text/plain" || strings.HasPrefix(t, "text/plain;") {
			return "", true
		}
	}
	if slices.Contains(types, "image/png") {
		return "image/png", true
	}
	for _, t := range types {
		if strings.HasPrefix(t, "image/") {
			return t, true
		}
	}
	return "", false
}

func readClipboard() (clip, bool) {
	wl := []string{"wl-paste", "--no-newline"}
	x := [][]string{{"xclip", "-selection", "clipboard", "-o"}, {"xsel", "--clipboard", "--output"}}
	var c []string
	if wayland() {
		c = firstTool(append([][]string{wl}, x...)...)
	} else {
		c = firstTool(append(x, wl)...)
	}
	if c == nil {
		return clip{}, false
	}
	var got clip
	list, typeFlag := []string{"wl-paste", "--list-types"}, "--type"
	if c[0] == "xclip" {
		list, typeFlag = append(slices.Clone(c), "-t", "TARGETS"), "-t"
	}
	if c[0] != "xsel" { // which only knows text
		out, err := clipOutput(list...)
		if err != nil {
			return clip{}, false
		}
		mime, ok := clipFormat(strings.Fields(string(out)))
		if !ok {
			return clip{}, false
		}
		if mime != "" {
			c = append(c, typeFlag, mime)
		}
		got.mime = mime
	}
	out, err := clipOutput(c...)
	if err != nil || len(out) == 0 {
		return clip{}, false
	}
	got.data = out
	return got, true
}

// pasteAndRestore pastes text via Ctrl+V and restores what was copied before (text, an image
// or files). If pasting fails, the text stays on the clipboard.
func pasteAndRestore(text string) error {
	prev, hadPrev := readClipboard()
	if err := copyText(text); err != nil {
		return err
	}
	time.Sleep(50 * time.Millisecond)
	if err := sendPaste(); err != nil {
		return err
	}
	time.Sleep(180 * time.Millisecond)
	// Leave the clipboard alone if something else was copied meanwhile.
	if now, ok := readClipboard(); hadPrev && ok && now.mime == "" && string(now.data) == text {
		_ = setClipboard(prev)
	}
	return nil
}

// typeText types text directly into the focused window without touching the clipboard.
func typeText(text string) error {
	if text == "" {
		return nil
	}
	wtype := []string{"wtype", "--", text}
	xdotool := []string{"xdotool", "type", "--clearmodifiers", "--", text}
	ydotool := []string{"ydotool", "type", "--", text}
	var c []string
	if wayland() {
		c = firstTool(wtype, ydotool)
	} else {
		c = firstTool(xdotool, ydotool)
	}
	if c == nil {
		return errors.New("no key sender (install wtype, xdotool or ydotool)")
	}
	return exec.Command(c[0], c[1:]...).Run()
}

// notify shows msg in one notification that each press updates (its id is kept in a file,
// since each press may be a new process). Status updates are transient so they stay out
// of the notification list; keep=true (errors) leaves them there.
func (a *app) notify(msg string, ms int, keep bool) {
	if _, err := exec.LookPath("notify-send"); err != nil {
		return
	}
	idFile := runFile("notify-id")
	id := "0"
	if b, err := os.ReadFile(idFile); err == nil {
		id = strings.TrimSpace(string(b))
	}
	args := []string{"-a", "Hearsay", "-t", strconv.Itoa(ms), "-p", "-r", id}
	if !keep {
		args = append(args, "-e")
	}
	out, err := exec.Command("notify-send", append(args, "Hearsay", msg)...).Output()
	if err == nil {
		os.WriteFile(idFile, out, 0o600)
	}
}

func detachConsole() {}
