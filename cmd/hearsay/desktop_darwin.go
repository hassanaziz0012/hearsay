package main

import (
	"os/exec"
	"strings"
	"time"
)

func copyText(text string) error {
	cmd := exec.Command("pbcopy")
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

func readClipboardText() (string, bool) {
	out, err := exec.Command("pbpaste").Output()
	// Empty also when an image or files are copied, which pbpaste can't read.
	if err != nil || len(out) == 0 {
		return "", false
	}
	return string(out), true
}

// sendPaste presses Cmd+V in the focused window. macOS asks once for the Accessibility
// permission (for the terminal or for hearsay itself, whichever runs it).
func sendPaste() error {
	return exec.Command("osascript", "-e",
		`tell application "System Events" to keystroke "v" using command down`).Run()
}

// pasteAndRestore pastes text via Cmd+V and restores the previous clipboard text afterwards.
func pasteAndRestore(text string) error {
	prev, hadPrev := readClipboardText()
	if err := copyText(text); err != nil {
		return err
	}
	time.Sleep(50 * time.Millisecond)
	if err := sendPaste(); err != nil {
		return err // the text stays on the clipboard
	}
	time.Sleep(180 * time.Millisecond)
	// Leave the clipboard alone if something else was copied meanwhile.
	if now, ok := readClipboardText(); hadPrev && ok && now == text {
		_ = copyText(prev)
	}
	return nil
}

// typeText types text directly into the focused window without touching the clipboard.
func typeText(text string) error {
	if text == "" {
		return nil
	}
	q := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return exec.Command("osascript", "-e",
		`tell application "System Events" to keystroke "`+q.Replace(text)+`"`).Run()
}

func (a *app) notify(msg string, ms int, keep bool) {
	q := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	exec.Command("osascript", "-e",
		`display notification "`+q.Replace(msg)+`" with title "Hearsay"`).Run()
}

func detachConsole() {}
