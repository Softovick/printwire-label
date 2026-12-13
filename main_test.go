package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/softovick/printwire-label/label"
)

func TestPreviewEndpoint(t *testing.T) {
	body, err := json.Marshal(label.Data{
		Name:   "Widget",
		Specs:  "ABS · 180 g",
		Serial: "SN-42",
		Paper:  "label50x30",
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/preview", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	(&app{}).preview(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	img, err := png.Decode(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	if got := img.Bounds().Size(); got != (image.Point{X: 384, Y: 240}) {
		t.Fatalf("preview size = %v", got)
	}
}

func TestPreviewEndpointRejectsBadInput(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/preview", strings.NewReader(`{"name":"Widget"}`))
	rec := httptest.NewRecorder()
	(&app{}).preview(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
}
