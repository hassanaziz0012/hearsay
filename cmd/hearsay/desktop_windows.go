package main

import (
	"errors"
	"os"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	user32                   = syscall.NewLazyDLL("user32.dll")
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	openClipboard            = user32.NewProc("OpenClipboard")
	closeClipboard           = user32.NewProc("CloseClipboard")
	emptyClipboard           = user32.NewProc("EmptyClipboard")
	getClipboardData         = user32.NewProc("GetClipboardData")
	setClipboardData         = user32.NewProc("SetClipboardData")
	enumClipboardFormats     = user32.NewProc("EnumClipboardFormats")
	getClipboardSeqNum       = user32.NewProc("GetClipboardSequenceNumber")
	registerClipboardFormatW = user32.NewProc("RegisterClipboardFormatW")
	sendInput                = user32.NewProc("SendInput")
	keybdEvent               = user32.NewProc("keybd_event")
	getAsyncKeyState         = user32.NewProc("GetAsyncKeyState")
	globalAlloc              = kernel32.NewProc("GlobalAlloc")
	globalFree               = kernel32.NewProc("GlobalFree")
	globalLock               = kernel32.NewProc("GlobalLock")
	globalUnlock             = kernel32.NewProc("GlobalUnlock")
	globalSize               = kernel32.NewProc("GlobalSize")
	moveMemory               = kernel32.NewProc("RtlMoveMemory")
	consoleProcs             = kernel32.NewProc("GetConsoleProcessList")
	freeConsole              = kernel32.NewProc("FreeConsole")
)

const (
	cfText        = 1
	cfOEMText     = 7
	cfDIB         = 8
	cfUnicodeText = 13
	cfHDrop       = 15
	cfLocale      = 16
	cfDIBV5       = 17

	gmemMoveable = 0x0002

	inputKeyboard    = 1
	vkTab            = 0x09
	vkReturn         = 0x0D
	vkControl        = 0x11
	vkV              = 0x56
	keyeventfKeyup   = 0x0002
	keyeventfUnicode = 0x0004

	// Cap clipboard snapshot sizes so a giant image in an editor never stalls pasting.
	maxClipFormatBytes = 32 << 20
	maxClipTotalBytes  = 64 << 20
	// Wait after Ctrl+V before restoring the previous clipboard so slow apps finish reading it.
	pasteRestoreDelay = 180 * time.Millisecond
)

// winInput matches Win32 INPUT for keyboard events. MOUSEINPUT is 8 bytes larger than
// KEYBDINPUT on both 32-bit and 64-bit Windows, so pad brings the struct to sizeof(INPUT).
type keybdInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

type winInput struct {
	typ uint32
	ki  keybdInput
	pad [8]byte
}

type clipFormat struct {
	format uintptr
	data   []byte
}

func openClipboardRetry() error {
	// Another program may have the clipboard open for a moment.
	for i := 0; ; i++ {
		r, _, err := openClipboard.Call(0)
		if r != 0 {
			return nil
		}
		if i == 10 {
			return err
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func registerClipFormat(name string) uintptr {
	p, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return 0
	}
	r, _, _ := registerClipboardFormatW.Call(uintptr(unsafe.Pointer(p)))
	return r
}

// setClipBytes copies data into a moveable global block and hands it to the open clipboard.
func setClipBytes(format uintptr, data []byte) error {
	if len(data) == 0 {
		return nil
	}
	size := uintptr(len(data))
	h, _, err := globalAlloc.Call(gmemMoveable, size)
	if h == 0 {
		return err
	}
	p, _, err := globalLock.Call(h)
	if p == 0 {
		globalFree.Call(h)
		return err
	}
	moveMemory.Call(p, uintptr(unsafe.Pointer(&data[0])), size)
	globalUnlock.Call(h)
	// On success the clipboard owns the memory.
	if r, _, err := setClipboardData.Call(format, h); r == 0 {
		globalFree.Call(h)
		return err
	}
	return nil
}

// setClipDword writes a 4-byte DWORD to the open clipboard (used for Windows history flags).
func setClipDword(format uintptr, val uint32) {
	if format == 0 {
		return
	}
	b := []byte{byte(val), byte(val >> 8), byte(val >> 16), byte(val >> 24)}
	_ = setClipBytes(format, b)
}

// markClipPrivate tells Windows Clipboard History (Win+V), Cloud Clipboard and clipboard
// monitors to ignore the current clipboard write.
func markClipPrivate() {
	setClipDword(registerClipFormat("CanIncludeInClipboardHistory"), 0)
	setClipDword(registerClipFormat("CanUploadToCloudClipboard"), 0)
	setClipDword(registerClipFormat("ExcludeClipboardContentFromMonitorProcessing"), 1)
}

func copyText(text string) error {
	return copyTextFlags(text, false)
}

func copyTextFlags(text string, private bool) error {
	u, err := syscall.UTF16FromString(text)
	if err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := openClipboardRetry(); err != nil {
		return err
	}
	defer closeClipboard.Call()
	emptyClipboard.Call()

	raw := unsafe.Slice((*byte)(unsafe.Pointer(&u[0])), len(u)*2)
	if err := setClipBytes(cfUnicodeText, raw); err != nil {
		return err
	}
	if private {
		markClipPrivate()
	}
	return nil
}

// snapshotClipboard saves safe HGLOBAL clipboard formats (text, HTML, RTF, images, files)
// so they can be restored after a temporary paste. Non-HGLOBAL handles (like HBITMAP or OLE
// COM objects) are skipped; Windows synthesizes CF_BITMAP from CF_DIB/CF_DIBV5.
func snapshotClipboard() (items []clipFormat, hadAny bool) {
	safe := map[uintptr]bool{
		cfText: true, cfOEMText: true, cfDIB: true, cfUnicodeText: true,
		cfHDrop: true, cfLocale: true, cfDIBV5: true,
	}
	for _, name := range []string{
		"HTML Format",
		"Rich Text Format",
		"PNG",
		"Preferred DropEffect",
		"FileNameW",
		"UniformResourceLocatorW",
	} {
		if id := registerClipFormat(name); id != 0 {
			safe[id] = true
		}
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := openClipboardRetry(); err != nil {
		return nil, false
	}
	defer closeClipboard.Call()

	var total int
	for f := uintptr(0); ; {
		f, _, _ = enumClipboardFormats.Call(f)
		if f == 0 {
			break
		}
		hadAny = true
		if !safe[f] {
			continue
		}
		h, _, _ := getClipboardData.Call(f)
		if h == 0 {
			continue
		}
		sz, _, _ := globalSize.Call(h)
		if sz == 0 || sz > maxClipFormatBytes || total+int(sz) > maxClipTotalBytes {
			continue
		}
		p, _, _ := globalLock.Call(h)
		if p == 0 {
			continue
		}
		buf := make([]byte, sz)
		moveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), p, sz)
		globalUnlock.Call(h)
		items = append(items, clipFormat{format: f, data: buf})
		total += int(sz)
	}
	return items, hadAny
}

func restoreClipboard(items []clipFormat, hadAny bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := openClipboardRetry(); err != nil {
		return
	}
	defer closeClipboard.Call()
	emptyClipboard.Call()
	if !hadAny || len(items) == 0 {
		return
	}
	for _, it := range items {
		_ = setClipBytes(it.format, it.data)
	}
	markClipPrivate()
}

func clipboardSequence() uintptr {
	r, _, _ := getClipboardSeqNum.Call()
	return r
}

// pasteAndRestore pastes text via Ctrl+V while hiding the temporary write from Windows
// Clipboard History, then puts the previous clipboard contents back if nothing else
// changed the clipboard in the meantime.
func pasteAndRestore(text string) error {
	saved, hadAny := snapshotClipboard()
	if err := copyTextFlags(text, true); err != nil {
		return err
	}
	seq := clipboardSequence()
	time.Sleep(50 * time.Millisecond)
	err := sendPaste()
	time.Sleep(pasteRestoreDelay)
	if clipboardSequence() == seq {
		if !hadAny || len(saved) > 0 {
			restoreClipboard(saved, hadAny)
		}
	}
	return err
}

// typeText sends text directly to the focused window via Win32 SendInput (KEYEVENTF_UNICODE)
// without touching the clipboard.
func typeText(text string) error {
	if text == "" {
		return nil
	}
	waitModifiersUp()
	// Normalize CRLF and CR to LF so newlines aren't typed twice.
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	units := utf16.Encode([]rune(text))
	if len(units) == 0 {
		return nil
	}

	const maxUnitsPerBatch = 32
	for i := 0; i < len(units); {
		end := i + maxUnitsPerBatch
		if end > len(units) {
			end = len(units)
		}
		// Never split a UTF-16 surrogate pair across batches.
		if end < len(units) && units[end-1] >= 0xD800 && units[end-1] <= 0xDBFF {
			end++
		}
		batch := make([]winInput, 0, (end-i)*2)
		for _, u := range units[i:end] {
			switch u {
			case '\n':
				batch = append(batch,
					winInput{typ: inputKeyboard, ki: keybdInput{wVk: vkReturn}},
					winInput{typ: inputKeyboard, ki: keybdInput{wVk: vkReturn, dwFlags: keyeventfKeyup}},
				)
			case '\t':
				batch = append(batch,
					winInput{typ: inputKeyboard, ki: keybdInput{wVk: vkTab}},
					winInput{typ: inputKeyboard, ki: keybdInput{wVk: vkTab, dwFlags: keyeventfKeyup}},
				)
			default:
				batch = append(batch,
					winInput{typ: inputKeyboard, ki: keybdInput{wScan: u, dwFlags: keyeventfUnicode}},
					winInput{typ: inputKeyboard, ki: keybdInput{wScan: u, dwFlags: keyeventfUnicode | keyeventfKeyup}},
				)
			}
		}
		r, _, err := sendInput.Call(uintptr(len(batch)), uintptr(unsafe.Pointer(&batch[0])), unsafe.Sizeof(batch[0]))
		if r == 0 {
			if err != nil && err != syscall.Errno(0) {
				return err
			}
			return errors.New("SendInput was blocked by the focused window")
		}
		i = end
		if i < len(units) {
			time.Sleep(2 * time.Millisecond)
		}
	}
	return nil
}

// waitModifiersUp waits until Shift, Ctrl, Alt and Windows keys are released: with Alt or
// Shift still held from the hotkey, the focused window would see modified keys.
func waitModifiersUp() {
	for end := time.Now().Add(2 * time.Second); modifiersDown() && time.Now().Before(end); {
		time.Sleep(20 * time.Millisecond)
	}
}

// sendPaste presses Ctrl+V in the focused window, once the hotkey's modifiers are up:
// with Alt or Shift still held, the window would get Ctrl+Alt+V.
func sendPaste() error {
	waitModifiersUp()
	for _, k := range [][2]uintptr{{vkControl, 0}, {vkV, 0}, {vkV, keyeventfKeyup}, {vkControl, keyeventfKeyup}} {
		keybdEvent.Call(k[0], 0, k[1], 0)
	}
	return nil
}

// modifiersDown reports whether Shift, Ctrl, Alt or a Windows key is held.
func modifiersDown() bool {
	for _, vk := range []uintptr{0x10, 0x11, 0x12, 0x5B, 0x5C} { // VK_SHIFT, VK_CONTROL, VK_MENU, VK_LWIN, VK_RWIN
		if r, _, _ := getAsyncKeyState.Call(vk); r&0x8000 != 0 {
			return true
		}
	}
	return false
}

// notify: Windows gets no notifications here, the tray icon shows the state. Without the
// tray an error (keep) would go unseen, so main shows it in a message box afterwards.
func (a *app) notify(msg string, ms int, keep bool) {
	if keep && a.alertErrors && !trayRunning() {
		a.unseen = append(a.unseen, msg)
	}
}

// detachConsole closes the console window Windows opens for `hearsay run` at login (or
// from Explorer), but not the terminal it was started from: that one has other processes.
func detachConsole() {
	if ownConsole() {
		freeConsole.Call()
		// The old handles are dead; nil makes newApp log to the file instead.
		os.Stdout, os.Stderr = nil, nil
	}
}
