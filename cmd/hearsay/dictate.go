package main

import (
	"fmt"
	"strings"
	"time"
)

// Dictation runs over the network through the app's PhoneServer: toggle, start and stop
// are in net.go.

func (a *app) requireKeyboard() error {
	if a.cfg.Keyboard == "" {
		return a.fail(fmt.Sprintf("no keyboard set. Put the IME component of the keyboard with Rambler in %s (\"keyboard\")", configPath()))
	}
	return nil
}

func (a *app) listening() {
	a.logf("listening")
	markListening()
	a.status("listening", "")
	a.notify("Listening… press again to paste", 2000, false)
}

// handOver gives the user the text a stop brought back (or says why there is none).
func (a *app) handOver(text string, paste bool) {
	a.heard = text
	a.copied = false
	switch {
	case !paste:
		a.notify("Cancelled", 2000, false)
	case strings.TrimSpace(text) == "":
		a.notify("Nothing heard", 2000, false)
	default:
		if a.stdout {
			fmt.Println(text)
		}
		a.deliver(text)
		a.logf("pasted")
	}
}

const (
	inputModeRestore = "restore"
	inputModeType    = "type"
	inputModePaste   = "paste"
)

func (c config) inputMode() string {
	switch c.InputMode {
	case inputModeType, inputModeRestore, inputModePaste:
		return c.InputMode
	default:
		return inputModePaste
	}
}

// deliver inserts or copies text according to the user's paste and inputMode settings. If
// the text can't be inserted, it's left on the clipboard, so a dictation is never lost.
func (a *app) deliver(text string) {
	if a.paste {
		var err error
		done := "Pasted"
		switch a.cfg.inputMode() {
		case inputModeType:
			done = "Typed"
			err = typeText(text)
		case inputModeRestore:
			err = pasteAndRestore(text)
		default:
			if !a.copy(text) {
				return
			}
			time.Sleep(50 * time.Millisecond)
			err = sendPaste()
		}
		if err == nil {
			a.notify(done, 2000, false)
			return
		}
		a.logf("%s: %v", a.cfg.inputMode(), err)
	}
	if a.copied || a.copy(text) {
		a.notify("Copied to clipboard", 2000, false)
	}
}

// copy puts the text on the clipboard, or tells the user why it can't.
func (a *app) copy(text string) bool {
	if err := copyText(text); err != nil {
		a.logf("copy: %v", err)
		a.notify("Done, but couldn't copy: "+err.Error(), 5000, true)
		return false
	}
	a.copied = true
	return true
}
