package main

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/softovick/printwire-go/mxw01"
	"github.com/softovick/printwire-label/label"
)

const maxCopies = 20

// forceHalfblocks keeps the half-block preview when the user asks for it.
var forceHalfblocks bool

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
	image      *image.Gray
	previewErr string
	status     string
	statusErr  bool
	printing   bool
	signature  string
	protocol   tea.ImageProtocol
}

func newModel() model {
	m := model{copies: 1, status: "Готово"}
	styles := textinput.DefaultDarkStyles()
	styles.Focused.Prompt = focusStyle
	styles.Blurred.Prompt = dimStyle
	for _, spec := range fieldSpecs {
		in := textinput.New()
		in.Prompt = spec.prompt
		in.Placeholder = spec.placeholder
		in.CharLimit = spec.limit
		in.SetStyles(styles)
		m.inputs = append(m.inputs, in)
	}
	m.inputs[0].SetValue("Мини-принтер MXW01")
	m.inputs[1].SetValue("BLE 5.0 · 203 dpi;48 мм · USB-C")
	m.inputs[2].SetValue("MXW01-2026-0001")
	m.inputs[0].Focus()
	m.refresh()
	return m
}

func (m model) Init() tea.Cmd {
	return tea.Batch(textinput.Blink, tea.RequestImageSupport)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		for i := range m.inputs {
			m.inputs[i].SetWidth(max(10, msg.Width-lipgloss.Width(fieldSpecs[i].prompt)-1))
		}
		return m, nil
	case tea.ImageSupportMsg:
		m.protocol = msg.Protocol
		return m, nil
	case printMsg:
		m.printing = false
		m.status, m.statusErr = msg.text, msg.err != nil
		if msg.err != nil {
			m.status = msg.err.Error()
		}
		return m, nil
	case tea.KeyPressMsg:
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
		case "ctrl+v":
			return m.openPNG()
		}
	}
	var cmd tea.Cmd
	m.inputs[m.focus], cmd = m.inputs[m.focus].Update(msg)
	m.refresh()
	return m, cmd
}

func (m *model) refocus() {
	m.inputs[m.focus].Blur()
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
		return
	}
	img, err := label.Render(d, paper)
	if err != nil {
		m.image = nil
		m.previewErr = err.Error()
		return
	}
	m.image = img
	m.previewErr = ""
}

func (m model) signatureValue() string {
	parts := make([]string, 0, len(m.inputs)+1)
	for _, in := range m.inputs {
		parts = append(parts, in.Value())
	}
	parts = append(parts, papers[m.paper].paper.Name)
	return strings.Join(parts, "\x00")
}

func (m model) previewRows() int {
	return max(2, m.height-9)
}

func (m model) View() tea.View {
	var b strings.Builder
	b.WriteString(titleStyle.Render("PRINTWIRE"))
	b.WriteString(dimStyle.Render(" · MXW01 · Go TUI " + version))
	b.WriteString("\n")
	for i := range m.inputs {
		b.WriteString(m.inputs[i].View())
		b.WriteString("\n")
	}
	protocol := m.protocol.String()
	if m.protocol == tea.ImageProtocolAuto {
		protocol = "поиск…"
	}
	fmt.Fprintf(&b, "%s · копий %d · графика: %s\n",
		dimStyle.Render(papers[m.paper].title),
		m.copies,
		protocol,
	)

	rows := m.previewRows()
	switch {
	case m.previewErr != "":
		b.WriteString(errorStyle.Render("! "+m.previewErr) + "\n")
		b.WriteString(strings.Repeat("\n", rows-1))
	case m.protocol == tea.ImageProtocolHalfBlocks && !forceHalfblocks:
		b.WriteString(dimStyle.Render("Терминал не поддерживает графику. Ctrl+V — открыть PNG 1:1.") + "\n")
		b.WriteString(strings.Repeat("\n", rows-1))
	default:
		b.WriteString(strings.Repeat("\n", rows))
	}

	status := m.status
	if m.statusErr {
		status = errorStyle.Render(status)
	}
	b.WriteString(status + "\n")
	b.WriteString(dimStyle.Render("Tab · F2 размер · F3/4 копии · F5 калибровка · ^P печать · ^S PNG · ^V просмотр · ^Q выход"))

	v := tea.NewView(b.String())
	v.AltScreen = true
	if m.image != nil && m.width > 0 && (m.protocol != tea.ImageProtocolHalfBlocks || forceHalfblocks) {
		v.Images = []tea.Image{{
			Image:  m.image,
			X:      0,
			Y:      7,
			Width:  m.width,
			Height: rows,
			Fit:    tea.FitContain,
		}}
	}
	return v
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
	path, err := m.writePNG()
	m.status, m.statusErr = "PNG: "+path, err != nil
	if err != nil {
		m.status = err.Error()
	}
	return m, nil
}

func (m model) openPNG() (tea.Model, tea.Cmd) {
	path, err := m.writePNG()
	if err != nil {
		m.status, m.statusErr = err.Error(), true
		return m, nil
	}
	if err := openPath(path).Start(); err != nil {
		m.status, m.statusErr = err.Error(), true
		return m, nil
	}
	m.status, m.statusErr = "Открыт: "+path, false
	return m, nil
}

func (m model) writePNG() (string, error) {
	if m.image == nil {
		return "", fmt.Errorf("макет с ошибкой: PNG не сохранён")
	}
	if err := os.MkdirAll("labels", 0o755); err != nil {
		return "", err
	}
	path := filepath.Join("labels", fileStem(m.inputs[2].Value())+".png")
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	err = png.Encode(f, m.image)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	return path, nil
}

func openPath(path string) *exec.Cmd {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", path)
	case "darwin":
		return exec.Command("open", path)
	default:
		return exec.Command("xdg-open", path)
	}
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

var version = "dev"

func main() {
	showVersion := flag.Bool("version", false, "print version and exit")
	protocol := flag.String("protocol", "auto", "image protocol: auto, kitty, sixel, iterm2, halfblocks")
	flag.Parse()
	if *showVersion {
		fmt.Println("printwire-label-tui", version)
		return
	}
	forceHalfblocks = strings.EqualFold(*protocol, "halfblocks")
	proto, err := imageProtocol(*protocol)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if _, err := tea.NewProgram(newModel(), tea.WithImageProtocol(proto)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func imageProtocol(name string) (tea.ImageProtocol, error) {
	switch strings.ToLower(name) {
	case "", "auto":
		return tea.ImageProtocolAuto, nil
	case "kitty":
		return tea.ImageProtocolKitty, nil
	case "sixel":
		return tea.ImageProtocolSixel, nil
	case "iterm2":
		return tea.ImageProtocolITerm2, nil
	case "halfblocks":
		return tea.ImageProtocolHalfBlocks, nil
	default:
		return 0, fmt.Errorf("unknown protocol %q", name)
	}
}
