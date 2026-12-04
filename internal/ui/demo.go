//go:build windows

package ui

import (
	"image"
	"image/color"

	"github.com/mevdschee/paint4win/internal/config"
	"github.com/mevdschee/paint4win/internal/paint"
	"github.com/rodrigocfd/windigo/win"
)

// With --demo paint4win opens with a picture that is made up, to make a
// screenshot of paint4win without a picture that is real. It is drawn
// here: a window of a program that does not exist, as a screenshot of it
// would be, and on it what paint4win is for: steps, an arrow, a callout, a
// highlight and a password that is hidden.

// The size of the picture of the demo, at 96 dots per inch.
const demoW, demoH = 640, 380

// Colours, as Windows counts them: blue first.
const (
	demoText   = 0x00202020
	demoGrey   = 0x00707070
	demoLine   = 0x00C8C8C8
	demoFace   = 0x00F3F3F3
	demoWhite  = 0x00FFFFFF
	demoAccent = 0x00C06700
)

// demoScene draws the screenshot of the demo. Places and sizes are in
// pixels at 96 dots per inch.
type demoScene struct {
	hdc uintptr
	app *App
}

func (d *demoScene) rect(x, y, w, h int) win.RECT {
	return win.RECT{Left: d.app.px(x), Top: d.app.px(y), Right: d.app.px(x + w), Bottom: d.app.px(y + h)}
}

func (d *demoScene) fill(x, y, w, h int, color uint32) {
	rc := d.rect(x, y, w, h)
	fillRect(d.hdc, &rc, color)
}

// box is a rectangle of a colour with a line around it.
func (d *demoScene) box(x, y, w, h int, line, color uint32) {
	d.fill(x, y, w, h, line)
	rc := d.rect(x, y, w, h)
	rc.Left, rc.Top, rc.Right, rc.Bottom = rc.Left+1, rc.Top+1, rc.Right-1, rc.Bottom-1
	fillRect(d.hdc, &rc, color)
}

func (d *demoScene) text(s string, x, y, w, h int, color uint32, flags uintptr) {
	rc := d.rect(x, y, w, h)
	procSetTextColor.Call(d.hdc, uintptr(color))
	drawText(d.hdc, s, &rc, flags|dtSingleLine|dtVCenter|dtNoPrefix)
}

// demo makes the picture of the demo the picture of the window.
func (a *App) demo() {
	p := newPicture(int(a.px(demoW)), int(a.px(demoH)))
	if p == nil {
		return
	}
	d := &demoScene{hdc: p.dc, app: a}
	old, _, _ := procSelectObject.Call(d.hdc, a.font)
	procSetBkMode.Call(d.hdc, 1) // TRANSPARENT

	// The window, with its title bar.
	d.box(0, 0, demoW, demoH, demoGrey, demoWhite)
	d.fill(1, 1, demoW-2, 32, demoFace)
	d.fill(1, 33, demoW-2, 1, demoLine)
	d.fill(12, 10, 14, 14, demoAccent)
	d.text("Example Mail - Add account", 36, 1, 300, 32, demoText, 0)
	d.text("–      □      ×", demoW-112, 1, 100, 32, demoGrey, dtRight)

	// The form.
	rows := []struct{ name, value string }{
		{"Your name", "Robin Example"},
		{"Email address", "robin@example.com"},
		{"Mail server", "mail.example.com"},
		{"Password", "correct-horse-battery"},
	}
	for i, row := range rows {
		y := 62 + i*52
		d.text(row.name, 40, y, 130, 30, demoGrey, 0)
		d.box(176, y, 250, 30, demoLine, demoWhite)
		d.text(row.value, 186, y, 232, 30, demoText, 0)
	}
	d.box(40, demoH-70, 16, 16, demoGrey, demoWhite)
	d.text("Keep me signed in on this computer", 64, demoH-76, 300, 28, demoText, 0)
	d.box(demoW-222, demoH-58, 92, 32, demoLine, demoFace)
	d.text("Cancel", demoW-222, demoH-58, 92, 32, demoText, dtCenter)
	d.box(demoW-120, demoH-58, 92, 32, demoAccent, demoAccent)
	d.text("Connect", demoW-120, demoH-58, 92, 32, demoWhite, dtCenter)

	procSelectObject.Call(d.hdc, old)
	img := p.image()
	p.free()

	// What is on it. The password is hidden first: that changes the
	// pixels, and what is laid on them after it stays what it is.
	k := func(v int) int { return int(a.px(v)) }
	box := func(x, y, w, h int) image.Rectangle { return image.Rect(k(x), k(y), k(x+w), k(y+h)) }
	red := color.RGBA{0xED, 0x1C, 0x24, 0xFF}
	font := paint.Font{Name: a.cfg.Font, Size: k(16)}
	pic := paint.New(img, a.typer)
	pic.Hide(box(182, 222, 238, 22), paint.Pixelate)
	for i := range 3 {
		pic.Add(&paint.Object{Kind: paint.Step, Box: box(8, 64+i*52, 26, 26), Ink: red, Font: font})
	}
	pic.Add(&paint.Object{Kind: paint.Highlight, Box: box(180, 170, 132, 22), Ink: highlightColors[config.HighlightYellow]})
	pic.Add(&paint.Object{Kind: paint.Callout, Box: image.Rectangle{Min: image.Pt(k(468), k(100)), Max: image.Pt(k(468), k(100))},
		To: image.Pt(k(318), k(181)), Ink: color.RGBA{0x20, 0x20, 0x20, 0xFF}, Fill: color.RGBA{0xFF, 0xF8, 0xC4, 0xFF},
		Width: k(2), Font: font, Text: "Ask your provider\nfor this name"})
	pic.Add(&paint.Object{Kind: paint.Arrow, From: image.Pt(k(430), k(300)), To: image.Pt(k(538), k(326)), Ink: red, Width: k(4)})
	pic.Add(&paint.Object{Kind: paint.Text, Box: image.Rectangle{Min: image.Pt(k(300), k(278)), Max: image.Pt(k(300), k(278))},
		Ink: red, Font: paint.Font{Name: a.cfg.Font, Size: k(18), Bold: true}, Text: "Then click here"})
	// As it comes back from a file: with nothing to undo.
	if data, err := pic.Encode(paint.FormatPNG); err == nil {
		if opened, err := paint.Decode(data, a.typer); err == nil {
			pic = opened
		}
	}
	a.setPicture(pic, "")
	a.setTool(toolSelect)
	a.view.choose(len(pic.Objects()) - 2) // the arrow, with its handles
}
