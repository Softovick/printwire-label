package label

import (
	"image"
	"strings"
	"testing"

	"github.com/softovick/printwire-go/mxw01"
)

func TestNormalizedDefaults(t *testing.T) {
	got, paper, err := (Data{Name: "  Widget ", Serial: " SN-1 "}).Normalized()
	if err != nil {
		t.Fatal(err)
	}
	if got.QR != "SN-1" {
		t.Fatalf("QR = %q, want serial", got.QR)
	}
	if got.Paper != "label50x30" || paper != mxw01.Label50x30 {
		t.Fatalf("paper = %q / %v", got.Paper, paper)
	}
	if got.Copies != 1 {
		t.Fatalf("copies = %d", got.Copies)
	}
}

func TestRenderDimensions(t *testing.T) {
	for _, paper := range []mxw01.Paper{mxw01.Label50x30, mxw01.Label40x30, mxw01.Label30x20} {
		t.Run(paper.Name, func(t *testing.T) {
			img, err := Render(Data{
				Name:   "MXW01 Mini Printer",
				Specs:  "BLE 5.0 · 384 dots\n48 mm printable · USB-C",
				Serial: "MXW01-2026-0001",
			}, paper)
			if err != nil {
				t.Fatal(err)
			}
			if got := img.Bounds().Dx(); got != paper.Printable() {
				t.Fatalf("width = %d, want %d", got, paper.Printable())
			}
			if got := img.Bounds().Dy(); got != paper.LabelHeight {
				t.Fatalf("height = %d, want %d", got, paper.LabelHeight)
			}
			if ink := countInk(img); ink < 500 {
				t.Fatalf("only %d ink pixels; label looks empty", ink)
			}
		})
	}
}

func TestRenderRejectsOverflow(t *testing.T) {
	_, err := Render(Data{
		Name:   "Widget",
		Specs:  strings.Repeat("very long specification line\n", 40),
		Serial: "SN-1",
	}, mxw01.Label50x30)
	if err == nil {
		t.Fatal("expected overflow error")
	}
}

func TestRenderRejectsDenseQR(t *testing.T) {
	_, err := Render(Data{
		Name:   "Widget",
		Serial: "SN-1",
		QR:     strings.Repeat("x", 200),
	}, mxw01.Label30x20)
	if err == nil {
		t.Fatal("expected dense QR error")
	}
}

func countInk(img *image.Gray) int {
	n := 0
	for _, p := range img.Pix {
		if p < 128 {
			n++
		}
	}
	return n
}
