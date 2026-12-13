package main

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/softovick/printwire-go/mxw01"
	"github.com/softovick/printwire-label/label"
	"golang.org/x/image/draw"
)

const maxCopies = 20

var papers = []struct {
	title string
	paper mxw01.Paper
}{
	{"50 × 30 мм", mxw01.Label50x30},
	{"40 × 30 мм", mxw01.Label40x30},
	{"30 × 20 мм", mxw01.Label30x20},
}

var fieldSpecs = []struct {
	prompt      string
	placeholder string
	limit       int
}{
	{"Название        ", "Мини-принтер MXW01", 120},
	{"Характеристики  ", "BLE 5.0 · 203 dpi;48 мм · USB-C", 600},
	{"Серийный        ", "MXW01-2026-0001", 80},
	{"QR              ", "пусто = серийный номер", 300},
	{"Принтер         ", "адрес или имя, пусто = автопоиск", 100},
}

var (
	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205"))
	dimStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	errorStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	focusStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("205")).Bold(true)
)

type printMsg struct {
	text string
	err  error
}

type model struct {
	inputs     []textinput.Model
	focus      int
	paper      int
	copies     int
	width      int
	height     int
	preview    string
	image      *image.Gray
	previewErr string
	status     string
	statusErr  bool
	printing   bool
	signature  string
}

func newModel() model {
	m := model{copies: 1, status: "Готово"}
	for _, spec := range fieldSpecs {
		in := textinput.New()
		in.Prompt = spec.prompt
		in.Placeholder = spec.placeholder
		in.CharLimit = spec.limit
		in.PromptStyle = dimStyle
		m.inputs = append(m.inputs, in)
	}
	m.inputs[0].SetValue("Мини-принтер MXW01")
	m.inputs[1].SetValue("BLE 5.0 · 203 dpi;48 мм · USB-C")
	m.inputs[2].SetValue("MXW01-2026-0001")
	m.inputs[0].PromptStyle = focusStyle
	m.inputs[0].Focus()
	return m
}

func (m model) Init() tea.Cmd { return textinput.Blink }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		for i := range m.inputs {
			m.inputs[i].Width = max(10, msg.Width-lipgloss.Width(fieldSpecs[i].prompt)-1)
		}
		m.signature = ""
		m.refresh()
		return m, nil
	case printMsg:
		m.printing = false
		m.status, m.statusErr = msg.text, msg.err != nil
		if msg.err != nil {
			m.status = msg.err.Error()
		}
		return m, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "ctrl+q":
			return m, tea.Quit
		case "tab", "down":
			m.focus = (m.focus + 1) % len(m.inputs)
			m.refocus()
			return m, nil
		case "shift+tab", "up":
			m.focus = (m.focus + len(m.inputs) - 1) % len(m.inputs)
			m.refocus()
			return m, nil
		case "f2":
			m.paper = (m.paper + 1) % len(papers)
			m.refresh()
			return m, nil
		case "f3":
			m.copies = m.copies%maxCopies + 1
			return m, nil
		case "f4":
			m.copies = (m.copies+maxCopies-2)%maxCopies + 1
			return m, nil
		case "f5":
			return m.calibrate()
		case "ctrl+p":
			return m.print()
		case "ctrl+s":
			return m.savePNG()
		}
	}
	var cmd tea.Cmd
	m.inputs[m.focus], cmd = m.inputs[m.focus].Update(msg)
	m.refresh()
	return m, cmd
}

func (m *model) refocus() {
	m.inputs[m.focus].Blur()
	for i := range m.inputs {
		if i == m.focus {
			m.inputs[i].PromptStyle = focusStyle
		} else {
			m.inputs[i].PromptStyle = dimStyle
		}
	}
	m.inputs[m.focus].Focus()
}

func (m *model) refresh() {
	sig := m.signatureValue()
	if sig == m.signature {
		return
	}
	m.signature = sig

	d, paper, err := label.Data{
		Name:   m.inputs[0].Value(),
		Specs:  strings.ReplaceAll(m.inputs[1].Value(), ";", "\n"),
		Serial: m.inputs[2].Value(),
		QR:     m.inputs[3].Value(),
		Paper:  papers[m.paper].paper.Name,
		Copies: 1,
	}.Normalized()
	if err != nil {
		m.image = nil
		m.previewErr = err.Error()
		m.preview = ""
		return
	}
	img, err := label.Render(d, paper)
	if err != nil {
		m.image = nil
		m.previewErr = err.Error()
		m.preview = ""
		return
	}
	m.image = img
	m.previewErr = ""
	m.preview = halfblocks(img, m.width, m.previewRows())
}

func (m model) signatureValue() string {
	parts := make([]string, 0, len(m.inputs)+3)
	for _, in := range m.inputs {
		parts = append(parts, in.Value())
	}
	parts = append(parts, papers[m.paper].paper.Name, fmt.Sprint(m.width), fmt.Sprint(m.height))
	return strings.Join(parts, "\x00")
}

func (m model) previewRows() int {
	return max(2, m.height-9)
}

func (m model) View() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("PRINTWIRE"))
	b.WriteString(dimStyle.Render(" · MXW01 · Go TUI"))
	b.WriteString("\n")
	for i := range m.inputs {
		b.WriteString(m.inputs[i].View())
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "%s · копий %d · %s\n",
		dimStyle.Render(papers[m.paper].title),
		m.copies,
		dimStyle.Render("превью блоками"),
	)
	if m.previewErr != "" {
		b.WriteString(errorStyle.Render("! "+m.previewErr) + "\n")
	} else {
		b.WriteString(m.preview)
	}
	status := m.status
	if m.statusErr {
		status = errorStyle.Render(status)
	}
	b.WriteString(status + "\n")
	b.WriteString(dimStyle.Render("Tab поле · F2 размер · F3/F4 копии · F5 калибровка · Ctrl+P печать · Ctrl+S PNG · Ctrl+Q выход"))
	return b.String()
}

func (m model) print() (tea.Model, tea.Cmd) {
	if m.printing {
		m.status, m.statusErr = "Печать уже идёт", false
		return m, nil
	}
	if m.image == nil {
		m.status, m.statusErr = "Макет с ошибкой: исправьте поля", true
		return m, nil
	}
	m.printing = true
	m.status, m.statusErr = "Подключаюсь и печатаю…", false
	img, paper, copies := m.image, papers[m.paper].paper, m.copies
	address := strings.TrimSpace(m.inputs[4].Value())
	return m, func() tea.Msg {
		bm, err := mxw01.RenderImage(img, mxw01.ImageOptions{
			Fit:       mxw01.FitNone,
			Dither:    mxw01.DitherNone,
			Threshold: 128,
		}, paper)
		if err != nil {
			return printMsg{err: err}
		}
		p, err := mxw01.Open(address, 20*time.Second)
		if err != nil {
			return printMsg{err: err}
		}
		defer p.Close()
		st, err := p.Status()
		if err != nil {
			return printMsg{err: err}
		}
		if err := st.Err(); err != nil {
			return printMsg{err: err}
		}
		started := time.Now()
		err = p.PrintLabels(copies, mxw01.DefaultJob(paper), func(int) (*mxw01.Bitmap, error) {
			return bm, nil
		})
		if err != nil {
			return printMsg{err: err}
		}
		return printMsg{text: fmt.Sprintf("Напечатано: %d за %.1f с", copies, time.Since(started).Seconds())}
	}
}

func (m model) calibrate() (tea.Model, tea.Cmd) {
	if m.printing {
		m.status, m.statusErr = "Принтер занят", false
		return m, nil
	}
	m.printing = true
	m.status, m.statusErr = "Калибровка: нужна лента с зазорами…", false
	address := strings.TrimSpace(m.inputs[4].Value())
	return m, func() tea.Msg {
		p, err := mxw01.Open(address, 20*time.Second)
		if err != nil {
			return printMsg{err: err}
		}
		defer p.Close()
		if err := p.Calibrate(); err != nil {
			return printMsg{err: err}
		}
		return printMsg{text: "Калибровка завершена"}
	}
}

func (m model) savePNG() (tea.Model, tea.Cmd) {
	if m.image == nil {
		m.status, m.statusErr = "Макет с ошибкой: PNG не сохранён", true
		return m, nil
	}
	if err := os.MkdirAll("labels", 0o755); err != nil {
		m.status, m.statusErr = err.Error(), true
		return m, nil
	}
	name := fileStem(m.inputs[2].Value()) + ".png"
	path := filepath.Join("labels", name)
	f, err := os.Create(path)
	if err != nil {
		m.status, m.statusErr = err.Error(), true
		return m, nil
	}
	err = png.Encode(f, m.image)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		m.status, m.statusErr = err.Error(), true
		return m, nil
	}
	m.status, m.statusErr = "PNG: "+path, false
	return m, nil
}

func fileStem(serial string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(serial) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	s := strings.Trim(b.String(), "-_")
	if s == "" {
		return "label"
	}
	runes := []rune(s)
	if len(runes) > 60 {
		s = string(runes[:60])
	}
	return s
}

// halfblocks draws a grayscale image with two pixels per terminal cell.
func halfblocks(img *image.Gray, cols, rows int) string {
	if cols <= 0 || rows <= 0 || img == nil {
		return ""
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	scale := math.Min(float64(cols)/float64(w), float64(rows*2)/float64(h))
	if scale > 1 {
		scale = 1
	}
	tw := max(1, int(math.Round(float64(w)*scale)))
	th := max(2, int(math.Round(float64(h)*scale)))
	if th%2 != 0 {
		th--
	}
	dst := image.NewGray(image.Rect(0, 0, tw, th))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)

	padX := (cols - tw) / 2
	padY := (rows - th/2) / 2
	var b strings.Builder
	for range padY {
		b.WriteString("\n")
	}
	for y := 0; y+1 < th; y += 2 {
		b.WriteString(strings.Repeat(" ", padX))
		for x := range tw {
			fmt.Fprintf(&b, "\x1b[38;5;%dm\x1b[48;5;%dm▀", ansiGray(dst.GrayAt(x, y).Y), ansiGray(dst.GrayAt(x, y+1).Y))
		}
		b.WriteString("\x1b[0m\n")
	}
	for lines := padY + th/2; lines < rows; lines++ {
		b.WriteString("\n")
	}
	return b.String()
}

func ansiGray(v uint8) int {
	return 232 + int(v)*23/255
}

var version = "dev"

func main() {
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println("printwire-label-tui", version)
		return
	}
	if _, err := tea.NewProgram(newModel(), tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
