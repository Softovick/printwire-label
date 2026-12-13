package label

import (
	"errors"
	"fmt"
	"image"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/skip2/go-qrcode"
	"github.com/softovick/printwire-go/mxw01"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	maxNameRunes   = 120
	maxSpecsRunes  = 600
	maxSerialRunes = 80
	maxQRRunes     = 300
	maxCopies      = 20
)

// Data is the form payload. Address and Copies are ignored by preview.
type Data struct {
	Name    string `json:"name"`
	Specs   string `json:"specs"`
	Serial  string `json:"serial"`
	QR      string `json:"qr"`
	Paper   string `json:"paper"`
	Address string `json:"address"`
	Copies  int    `json:"copies"`
}

func (d Data) Normalized() (Data, mxw01.Paper, error) {
	d.Name = strings.TrimSpace(d.Name)
	d.Specs = strings.TrimSpace(d.Specs)
	d.Serial = strings.TrimSpace(d.Serial)
	d.QR = strings.TrimSpace(d.QR)
	d.Address = strings.TrimSpace(d.Address)
	if d.Paper == "" {
		d.Paper = "label50x30"
	}
	if d.Copies == 0 {
		d.Copies = 1
	}
	if d.Copies < 1 || d.Copies > maxCopies {
		return Data{}, mxw01.Paper{}, fmt.Errorf("количество копий: 1..%d", maxCopies)
	}
	if d.Name == "" {
		return Data{}, mxw01.Paper{}, errors.New("укажите название продукта")
	}
	if d.Serial == "" {
		return Data{}, mxw01.Paper{}, errors.New("укажите серийный номер")
	}
	if d.QR == "" {
		d.QR = d.Serial
	}
	for _, f := range []struct {
		name string
		val  string
		max  int
	}{
		{"название", d.Name, maxNameRunes},
		{"характеристики", d.Specs, maxSpecsRunes},
		{"серийный номер", d.Serial, maxSerialRunes},
		{"QR", d.QR, maxQRRunes},
		{"адрес принтера", d.Address, 100},
	} {
		if utf8.RuneCountInString(f.val) > f.max {
			return Data{}, mxw01.Paper{}, fmt.Errorf("%s: не более %d символов", f.name, f.max)
		}
	}
	paper, err := mxw01.PaperByName(d.Paper)
	if err != nil {
		return Data{}, mxw01.Paper{}, err
	}
	if !paper.IsLabel() {
		return Data{}, mxw01.Paper{}, fmt.Errorf("%q: нужен размер этикетки, а не рулон", d.Paper)
	}
	return d, paper, nil
}

var (
	regularFont = mustParseFont(goregular.TTF)
	boldFont    = mustParseFont(gobold.TTF)
)

func mustParseFont(ttf []byte) *opentype.Font {
	f, err := opentype.Parse(ttf)
	if err != nil {
		panic(err)
	}
	return f
}

func newFace(f *opentype.Font, pt float64) (font.Face, error) {
	return opentype.NewFace(f, &opentype.FaceOptions{
		Size:    pt,
		DPI:     203,
		Hinting: font.HintingFull,
	})
}

// Render composes a label at the printer's native 1:1 size.
func Render(d Data, paper mxw01.Paper) (*image.Gray, error) {
	if !paper.IsLabel() || paper.LabelHeight <= 0 {
		return nil, fmt.Errorf("%q: not a label paper", paper.Name)
	}
	width, height := paper.Printable(), paper.LabelHeight
	scale := float64(height) / 240
	if scale < 0.6 {
		scale = 0.6
	}

	margin := max(8, int(math.Round(8*scale)))
	gap := max(7, int(math.Round(8*scale)))
	qrBox := int(math.Round(float64(height) * 0.55))
	if maxQR := width/2 - margin - gap; qrBox > maxQR {
		qrBox = maxQR
	}
	textX := margin + qrBox + gap
	textW := width - textX - margin
	if qrBox < 48 || textW < 80 {
		return nil, fmt.Errorf("слишком узкая этикетка: %d dots", width)
	}

	img := image.NewGray(image.Rect(0, 0, width, height))
	for i := range img.Pix {
		img.Pix[i] = 255
	}

	qrContent := d.QR
	if qrContent == "" {
		qrContent = d.Serial
	}
	qr, err := qrcode.New(qrContent, qrcode.Medium)
	if err != nil {
		return nil, fmt.Errorf("QR: %w", err)
	}
	modules := qr.Bitmap()
	module := qrBox / len(modules)
	if module < 3 {
		return nil, fmt.Errorf("QR слишком плотный (%d×%d модулей): сократите содержимое QR", len(modules), len(modules))
	}
	qrSize := len(modules) * module
	qrX := margin + (qrBox-qrSize)/2
	qrY := (height - qrSize) / 2
	for y, row := range modules {
		for x, on := range row {
			if on {
				fillRect(img, qrX+x*module, qrY+y*module, module, module)
			}
		}
	}

	lay, err := fitLayout(d, textW, height-2*margin, scale)
	if err != nil {
		return nil, err
	}
	defer lay.close()

	y := (height - lay.height()) / 2
	drawLines(img, lay.nameFace, lay.nameLines, textX, y, lay.nameLH)
	y += len(lay.nameLines) * lay.nameLH

	if len(lay.specLines) > 0 {
		y += lay.sep
		fillRect(img, textX, y, textW, 2)
		y += 2 + lay.sep
		drawLines(img, lay.specFace, lay.specLines, textX, y, lay.specLH)
		y += len(lay.specLines) * lay.specLH
	}

	y += lay.sep
	drawLines(img, lay.serialFace, lay.serialLines, textX, y, lay.serialLH)
	return img, nil
}

type labelLayout struct {
	nameFace, specFace, serialFace    font.Face
	nameLines, specLines, serialLines []string
	nameLH, specLH, serialLH          int
	sep                               int
}

func (l *labelLayout) height() int {
	total := len(l.nameLines) * l.nameLH
	if len(l.specLines) > 0 {
		total += l.sep*2 + 2 + len(l.specLines)*l.specLH
	}
	total += l.sep*2 + len(l.serialLines)*l.serialLH
	return total
}

func (l *labelLayout) close() {
	for _, f := range []font.Face{l.nameFace, l.specFace, l.serialFace} {
		if f != nil {
			f.Close()
		}
	}
}

// fitLayout shrinks all text together until the block fits. Shrinking only one
// section would make the label look unbalanced.
func fitLayout(d Data, width, available int, scale float64) (*labelLayout, error) {
	baseName := 11.5 * scale
	baseSpec := 7.6 * scale
	baseSerial := 8.8 * scale
	for factor := 1.0; factor >= 0.5; factor -= 0.04 {
		nameFace, err := newFace(boldFont, baseName*factor)
		if err != nil {
			return nil, err
		}
		nameLines := wrapText(d.Name, width, nameFace)
		serialFace, err := newFace(boldFont, baseSerial*factor)
		if err != nil {
			nameFace.Close()
			return nil, err
		}
		serialLines := wrapText("S/N "+d.Serial, width, serialFace)
		if len(nameLines) > 2 || len(serialLines) > 2 {
			nameFace.Close()
			serialFace.Close()
			continue
		}

		var specFace font.Face
		var specLines []string
		specLH := 0
		if strings.TrimSpace(d.Specs) != "" {
			specFace, err = newFace(regularFont, baseSpec*factor)
			if err != nil {
				nameFace.Close()
				serialFace.Close()
				return nil, err
			}
			specLines = wrapText(d.Specs, width, specFace)
			specLH = lineHeight(specFace, 1.15)
			if len(specLines) > 8 {
				nameFace.Close()
				specFace.Close()
				serialFace.Close()
				continue
			}
		}

		sep := max(4, int(math.Round(6*scale*factor)))
		lay := &labelLayout{
			nameFace: nameFace, specFace: specFace, serialFace: serialFace,
			nameLines: nameLines, specLines: specLines, serialLines: serialLines,
			nameLH: lineHeight(nameFace, 1.12), specLH: specLH,
			serialLH: lineHeight(serialFace, 1.12), sep: sep,
		}
		if lay.height() <= available {
			return lay, nil
		}
		lay.close()
	}
	return nil, errors.New("текст не помещается: сократите название или характеристики")
}

func drawLines(img *image.Gray, face font.Face, lines []string, x, y, lh int) {
	ascent := face.Metrics().Ascent.Ceil()
	d := font.Drawer{Dst: img, Src: image.Black, Face: face}
	for _, line := range lines {
		d.Dot = fixed.P(x, y+ascent)
		d.DrawString(line)
		y += lh
	}
}

func wrapText(s string, limit int, face font.Face) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var out []string
	for _, para := range strings.Split(s, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		line := ""
		for _, word := range words {
			for textWidth(face, word) > limit {
				if line != "" {
					out = append(out, line)
					line = ""
				}
				head, tail := splitWord(word, limit, face)
				out = append(out, head)
				word = tail
			}
			if word == "" {
				continue
			}
			switch {
			case line == "":
				line = word
			case textWidth(face, line+" "+word) <= limit:
				line += " " + word
			default:
				out = append(out, line)
				line = word
			}
		}
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func splitWord(word string, limit int, face font.Face) (string, string) {
	runes := []rune(word)
	n := len(runes)
	for n > 1 && textWidth(face, string(runes[:n])) > limit {
		n--
	}
	return string(runes[:n]), string(runes[n:])
}

func textWidth(face font.Face, s string) int {
	return font.MeasureString(face, s).Ceil()
}

func lineHeight(face font.Face, spacing float64) int {
	return int(math.Ceil(float64(face.Metrics().Height.Ceil()) * spacing))
}

func fillRect(img *image.Gray, x, y, w, h int) {
	if x < 0 {
		w += x
		x = 0
	}
	if y < 0 {
		h += y
		y = 0
	}
	if x+w > img.Bounds().Dx() {
		w = img.Bounds().Dx() - x
	}
	if y+h > img.Bounds().Dy() {
		h = img.Bounds().Dy() - y
	}
	if w <= 0 || h <= 0 {
		return
	}
	for yy := y; yy < y+h; yy++ {
		row := img.Pix[yy*img.Stride+x:]
		for i := 0; i < w; i++ {
			row[i] = 0
		}
	}
}
