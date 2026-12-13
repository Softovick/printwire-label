package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image/png"
	"log"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"sort"
	"sync"
	"time"

	"github.com/softovick/printwire-go/mxw01"
	"github.com/softovick/printwire-label/label"
)

//go:embed index.html
var indexHTML embed.FS

type app struct {
	ble sync.Mutex
}

type scanDevice struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	RSSI    int    `json:"rssi"`
}

type printResponse struct {
	Message     string `json:"message"`
	Paper       string `json:"paper"`
	Copies      int    `json:"copies"`
	Temperature int    `json:"temperature"`
}

var version = "dev"

func main() {
	listen := flag.String("listen", "127.0.0.1:8765", "HTTP listen address")
	noOpen := flag.Bool("no-open", false, "do not open the browser")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println("printwire-label", version)
		return
	}

	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Fatalf("listen %s: %v", *listen, err)
	}
	host, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		log.Fatal(err)
	}
	if host == "" || host == "::" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	url := "http://" + net.JoinHostPort(host, port) + "/"

	a := &app{}
	mux := http.NewServeMux()
	mux.HandleFunc("/", a.index)
	mux.HandleFunc("/api/preview", a.preview)
	mux.HandleFunc("/api/print", a.print)
	mux.HandleFunc("/api/scan", a.scan)

	log.Printf("Printwire Label: %s", url)
	if !*noOpen {
		go func() {
			time.Sleep(150 * time.Millisecond)
			if err := openBrowser(url); err != nil {
				log.Printf("open browser: %v", err)
			}
		}()
	}
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func (a *app) index(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	html, err := indexHTML.ReadFile("index.html")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(html)
}

func (a *app) preview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "только POST")
		return
	}
	d, paper, err := decodeLabel(w, r)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	img, err := label.Render(d, paper)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	if err := png.Encode(w, img); err != nil {
		log.Printf("preview: %v", err)
	}
}

func (a *app) print(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "только POST")
		return
	}
	d, paper, err := decodeLabel(w, r)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	img, err := label.Render(d, paper)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	bm, err := mxw01.RenderImage(img, mxw01.ImageOptions{
		Fit:       mxw01.FitNone,
		Dither:    mxw01.DitherNone,
		Threshold: 128,
	}, paper)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	a.ble.Lock()
	defer a.ble.Unlock()

	p, err := mxw01.Open(d.Address, 20*time.Second)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	defer p.Close()

	st, err := p.Status()
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	if err := st.Err(); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}

	job := mxw01.DefaultJob(paper)
	started := time.Now()
	if err := p.PrintLabels(d.Copies, job, func(int) (*mxw01.Bitmap, error) {
		return bm, nil
	}); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, printResponse{
		Message:     fmt.Sprintf("Напечатано: %d. За %.1f с.", d.Copies, time.Since(started).Seconds()),
		Paper:       paper.Name,
		Copies:      d.Copies,
		Temperature: st.Temperature,
	})
}

func (a *app) scan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "только GET")
		return
	}
	a.ble.Lock()
	defer a.ble.Unlock()

	ctx, cancel := context.WithTimeout(r.Context(), 9*time.Second)
	defer cancel()
	devices, err := mxw01.Scan(ctx, 8*time.Second)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	out := make([]scanDevice, 0, len(devices))
	for _, d := range devices {
		if d.IsPrinter() {
			out = append(out, scanDevice{Name: d.Name, Address: d.Address, RSSI: d.RSSI})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RSSI > out[j].RSSI })
	writeJSON(w, http.StatusOK, map[string]any{"devices": out})
}

func decodeLabel(w http.ResponseWriter, r *http.Request) (label.Data, mxw01.Paper, error) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	defer r.Body.Close()
	var d label.Data
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return label.Data{}, mxw01.Paper{}, fmt.Errorf("некорректный запрос: %w", err)
	}
	return d.Normalized()
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}
