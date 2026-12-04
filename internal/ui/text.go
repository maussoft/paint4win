//go:build windows

package ui

// The letters of the objects, drawn with the fonts of Windows. The picture
// asks for them through paint.Typesetter.

import (
	"image"
	"strings"
	"syscall"
	"unsafe"

	"github.com/mevdschee/paint4win/internal/paint"
)

// textMetric is TEXTMETRICW.
type textMetric struct {
	Height, Ascent, Descent, InternalLeading, ExternalLeading int32
	AveCharWidth, MaxCharWidth, Weight, Overhang              int32
	DigitizedAspectX, DigitizedAspectY                        int32
	FirstChar, LastChar, DefaultChar, BreakChar               uint16
	Italic, Underlined, StruckOut, PitchAndFamily, CharSet    byte
}

// fontOf is the font of Windows for a font of the picture, with letters of
// a height in pixels. The edges of the letters are smooth in grey, not in
// colours: they are laid on the picture in any colour.
func fontOf(f paint.Font, height int) uintptr {
	lf := logFont{Height: -int32(max(1, height)), Weight: 400, CharSet: 1, Quality: 4} // DEFAULT_CHARSET, ANTIALIASED_QUALITY
	if f.Bold {
		lf.Weight = 700
	}
	if f.Italic {
		lf.Italic = 1
	}
	name, _ := syscall.UTF16FromString(f.Name)
	copy(lf.FaceName[:31], name)
	return createFont(&lf)
}

// typeFont is a font that the typesetter made.
type typeFont struct {
	h      uintptr
	height int // of a line
	lean   int // how far past its width a slanted letter can go
}

// typesetter draws the text of the objects.
type typesetter struct {
	dc    uintptr // to measure with
	fonts map[paint.Font]*typeFont
}

func newTypesetter() *typesetter {
	dc, _, _ := procCreateCompatibleDC.Call(0)
	return &typesetter{dc: dc, fonts: map[paint.Font]*typeFont{}}
}

func (t *typesetter) free() {
	t.forget()
	if t.dc != 0 {
		procDeleteDC.Call(t.dc)
		t.dc = 0
	}
}

// forget frees the fonts, which are made again when they are asked for.
func (t *typesetter) forget() {
	for f, tf := range t.fonts {
		deleteObject(tf.h)
		delete(t.fonts, f)
	}
}

// font returns the font of Windows for a font, nil when there is none.
func (t *typesetter) font(f paint.Font) *typeFont {
	if tf, ok := t.fonts[f]; ok {
		return tf
	}
	if t.dc == 0 || f.Size < 1 {
		return nil
	}
	if len(t.fonts) > 64 { // a picture that is made larger asks for many sizes
		t.forget()
	}
	h := fontOf(f, f.Size)
	if h == 0 {
		return nil
	}
	old, _, _ := procSelectObject.Call(t.dc, h)
	var tm textMetric
	procGetTextMetricsW.Call(t.dc, uintptr(unsafe.Pointer(&tm)))
	procSelectObject.Call(t.dc, old)
	tf := &typeFont{h: h, height: max(1, int(tm.Height))}
	if f.Italic {
		tf.lean = f.Size / 4
	}
	t.fonts[f] = tf
	return tf
}

// lines returns the lines of a text as Windows wants them. A tab is drawn
// as a box, so it is spaces here.
func lines(text string) [][]uint16 {
	var out [][]uint16
	for _, line := range strings.Split(strings.ReplaceAll(text, "\t", "    "), "\n") {
		u, _ := syscall.UTF16FromString(strings.ReplaceAll(line, "\x00", ""))
		out = append(out, u[:len(u)-1])
	}
	return out
}

// Size returns the width and the height of a text.
func (t *typesetter) Size(f paint.Font, text string) image.Point {
	tf := t.font(f)
	if tf == nil {
		return image.Pt(f.Size/2*len(text), f.Size)
	}
	old, _, _ := procSelectObject.Call(t.dc, tf.h)
	all := lines(text)
	w := 0
	for _, line := range all {
		if len(line) > 0 {
			var sz size
			procGetTextExtentPoint32W.Call(t.dc, uintptr(unsafe.Pointer(&line[0])), uintptr(len(line)), uintptr(unsafe.Pointer(&sz)))
			w = max(w, int(sz.cx))
		}
	}
	procSelectObject.Call(t.dc, old)
	return image.Pt(w+tf.lean, len(all)*tf.height)
}

// Draw returns how much of every pixel a text covers.
func (t *typesetter) Draw(f paint.Font, text string) *image.Alpha {
	tf := t.font(f)
	size := t.Size(f, text)
	if tf == nil || size.X <= 0 || size.Y <= 0 {
		return nil
	}
	// White letters on black: how light a pixel is, is how much of it a
	// letter covers.
	pic := newPicture(size.X, size.Y)
	if pic == nil {
		return nil
	}
	defer pic.free()
	clear(pic.pix)
	old, _, _ := procSelectObject.Call(pic.dc, tf.h)
	procSetBkMode.Call(pic.dc, 1) // TRANSPARENT
	procSetTextColor.Call(pic.dc, 0x00FFFFFF)
	for i, line := range lines(text) {
		if len(line) > 0 {
			procTextOutW.Call(pic.dc, 0, uintptr(i*tf.height), uintptr(unsafe.Pointer(&line[0])), uintptr(len(line)))
		}
	}
	procSelectObject.Call(pic.dc, old)
	procGdiFlush.Call() // what was drawn is in the pixels
	mask := image.NewAlpha(image.Rect(0, 0, size.X, size.Y))
	for i := range mask.Pix {
		mask.Pix[i] = pic.pix[i*4+1]
	}
	return mask
}
