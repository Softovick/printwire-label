package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestViewRendersLabel(t *testing.T) {
	m := newModel()
	m.width, m.height = 100, 30
	if m.image == nil {
		t.Fatalf("no preview: %s", m.previewErr)
	}
	view := m.View()
	for _, want := range []string{"PRINTWIRE", "Go TUI " + version, "50 × 30", "копий 1"} {
		if !strings.Contains(view.Content, want) {
			t.Fatalf("view misses %q", want)
		}
	}
	if len(view.Images) != 1 {
		t.Fatalf("images = %d, want 1", len(view.Images))
	}
	img := view.Images[0]
	if img.X != 0 || img.Y != 7 || img.Width != 100 || img.Height != m.previewRows() {
		t.Fatalf("image box = %d,%d %dx%d", img.X, img.Y, img.Width, img.Height)
	}
}

func TestViewReportsBadLabel(t *testing.T) {
	m := newModel()
	m.width, m.height = 100, 30
	m.inputs[0].SetValue("")
	m.refresh()
	if m.previewErr == "" {
		t.Fatal("expected a render error")
	}
	if view := m.View(); !strings.Contains(view.Content, "!") || len(view.Images) != 0 {
		t.Fatal("view does not show the error without an image")
	}
}

func TestHalfblocksModeShowsHint(t *testing.T) {
	m := newModel()
	m.width, m.height = 100, 30
	m.protocol = tea.ImageProtocolHalfBlocks
	v := m.View()
	if len(v.Images) != 0 {
		t.Fatal("halfblocks fallback still draws an image")
	}
	if !strings.Contains(v.Content, "Ctrl+V") {
		t.Fatal("no PNG hint in fallback")
	}
}

func TestCopiesWrap(t *testing.T) {
	m := newModel()
	next, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyF4})
	m = next.(model)
	if m.copies != maxCopies {
		t.Fatalf("F4 from 1 gives %d, want %d", m.copies, maxCopies)
	}
	next, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyF3})
	m = next.(model)
	if m.copies != 1 {
		t.Fatalf("F3 from %d gives %d, want 1", maxCopies, m.copies)
	}
}
