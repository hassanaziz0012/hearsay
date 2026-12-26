package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Recent dictation history: keeps the last few dictations in history.json in the config dir
// so the user can copy one back to the clipboard if it went into the wrong window. Kept
// separate from stats.jsonl and never included in bug reports.

const historyLimit = 5

// HistoryItem is one recent dictation shown on the Status page.
type HistoryItem struct {
	ID   int64  `json:"id"`   // Unix milliseconds
	Time int64  `json:"time"` // Unix seconds
	Text string `json:"text"`
}

func historyPath() string { return filepath.Join(configDir(), "history.json") }

func (c config) historyOn() bool { return c.History != nil && *c.History }

// loadHistory returns saved recent dictations, newest first. A missing or unreadable file
// returns an empty slice so the window stays usable.
func loadHistory() ([]HistoryItem, error) {
	b, err := os.ReadFile(historyPath())
	if errors.Is(err, fs.ErrNotExist) {
		return []HistoryItem{}, nil
	}
	if err != nil {
		return nil, err
	}
	var items []HistoryItem
	if err := json.Unmarshal(b, &items); err != nil {
		return []HistoryItem{}, nil
	}
	if items == nil {
		return []HistoryItem{}, nil
	}
	return items, nil
}

func saveHistory(items []HistoryItem) error {
	if len(items) > historyLimit {
		items = items[:historyLimit]
	}
	b, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(configDir(), 0o755); err != nil {
		return err
	}
	return writeAtomic(historyPath(), append(b, '\n'))
}

// recordHistory saves a finished dictation when history is enabled. Cancelled, empty, and
// setup test dictations are skipped.
func (a *app) recordHistory(text string, paste bool) {
	if a.noStats || !paste || !a.cfg.historyOn() || strings.TrimSpace(text) == "" {
		return
	}
	items, err := loadHistory()
	if err != nil {
		a.logf("history load: %v", err)
		items = nil
	}
	now := time.Now()
	entry := HistoryItem{
		ID:   now.UnixMilli(),
		Time: now.Unix(),
		Text: text,
	}
	if len(items) > 0 && entry.ID <= items[0].ID {
		entry.ID = items[0].ID + 1
	}
	items = append([]HistoryItem{entry}, items...)
	if len(items) > historyLimit {
		items = items[:historyLimit]
	}
	if err := saveHistory(items); err != nil {
		a.logf("history save: %v", err)
	}
}

func deleteHistoryItem(id int64) error {
	items, err := loadHistory()
	if err != nil {
		return err
	}
	kept := make([]HistoryItem, 0, len(items))
	for _, it := range items {
		if it.ID != id {
			kept = append(kept, it)
		}
	}
	if len(kept) == 0 {
		return clearHistory()
	}
	return saveHistory(kept)
}

func clearHistory() error {
	if err := os.Remove(historyPath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
