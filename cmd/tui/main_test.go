package main

import (
	"image"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestViewRendersLabel(t *testing.T) {
	m := newModel()
	m.width, m.height = 100, 30
	m.refresh()
	if m.image == nil {
		t.Fatalf("no preview: %s", m.previewErr)
	}
	view := m.View()
	for _, want := range []string{"PRINTWIRE", "50 × 30", "копий 1", "▀"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view misses %q", want)
		}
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
	if !strings.Contains(m.View(), "!") {
		t.Fatal("view does not show the error")
	}
}

func TestHalfblocksFits(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 384, 240))
	out := halfblocks(img, 40, 10)
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != 10 {
		t.Fatalf("lines = %d, want 10", len(lines))
	}
	if got := strings.Count(out, "▀"); got != 32*10 {
		t.Fatalf("cells = %d, want 320", got)
	}
}

func TestHalfblocksTooSmall(t *testing.T) {
	if got := halfblocks(image.NewGray(image.Rect(0, 0, 384, 240)), 0, 5); got != "" {
		t.Fatalf("got %q for zero width", got)
	}
}

func TestCopiesWrap(t *testing.T) {
	m := newModel()
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyF4})
	m = next.(model)
	if m.copies != maxCopies {
		t.Fatalf("F4 from 1 gives %d, want %d", m.copies, maxCopies)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyF3})
	m = next.(model)
	if m.copies != 1 {
		t.Fatalf("F3 from %d gives %d, want 1", maxCopies, m.copies)
	}
}
