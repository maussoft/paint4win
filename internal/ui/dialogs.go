//go:build windows

package ui

import (
	"image/color"
	"math"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"github.com/mevdschee/paint4win/internal/paint"
	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
)

func label(parent ui.Parent, text string, x, y, cx int) *ui.Static {
	return ui.NewStatic(parent, ui.OptsStatic().Text(text).Position(ui.Dpi(x, y+3)).Size(ui.Dpi(cx, 20)))
}

func okCancel(wnd *ui.Modal, x, y int) (*ui.Button, *ui.Button) {
	ok := ui.NewButton(wnd, ui.OptsButton().Text("OK").Position(ui.Dpi(x, y)).
		CtrlId(uint16(co.ID_OK)).CtrlStyle(co.BS_DEFPUSHBUTTON))
	cancel := ui.NewButton(wnd, ui.OptsButton().Text("Cancel").Position(ui.Dpi(x+96, y)).
		CtrlId(uint16(co.ID_CANCEL)))
	cancel.On().BnClicked(func() { closeModal(wnd) })
	return ok, cancel
}

// checkBox makes a check box with a label. In dark mode the label is a
// separate text (a themed check box draws its text black, also in dark
// mode); clicking it toggles the box.
func checkBox(parent ui.Parent, text string, x, y, cx int, checked bool) *ui.CheckBox {
	state := co.BST_UNCHECKED
	if checked {
		state = co.BST_CHECKED
	}
	if !darkMode {
		return ui.NewCheckBox(parent, ui.OptsCheckBox().Text(text).Position(ui.Dpi(x, y+2)).Size(ui.Dpi(cx, 20)).State(state))
	}
	box := ui.NewCheckBox(parent, ui.OptsCheckBox().Position(ui.Dpi(x, y+2)).Size(ui.Dpi(18, 20)).State(state))
	lbl := ui.NewStatic(parent, ui.OptsStatic().Text(strings.ReplaceAll(text, "&", "")).Position(ui.Dpi(x+19, y+4)).Size(ui.Dpi(cx-19, 18)).
		CtrlStyle(co.SS_LEFT|co.SS_NOTIFY))
	lbl.On().StnClicked(func() {
		if r, _, _ := procIsWindowEnabled.Call(uintptr(box.Hwnd())); r != 0 {
			box.SetCheckAndTrigger(!box.IsChecked())
		}
	})
	return box
}

// first gives a box of a dialog the focus when the dialog opens, with what
// is in it selected, so that typing replaces it. Without it the focus is
// on the first thing in the dialog, which is a text.
func first(wnd *ui.Modal, box *ui.Edit) {
	wnd.On().WmCreate(func(_ ui.WmCreate) int {
		wnd.UiThread(func() {
			box.Focus()
			box.SetSelection(0, -1)
		})
		return 0
	})
}

// number makes a box to type a number in.
func number(parent ui.Parent, value, x, y int) *ui.Edit {
	return ui.NewEdit(parent, ui.OptsEdit().Text(strconv.Itoa(value)).Position(ui.Dpi(x, y)).Width(ui.DpiX(90)).
		CtrlStyle(co.ES_AUTOHSCROLL|co.ES_NUMBER))
}

// typedNumber is the number in a box, and whether it is one.
func typedNumber(e *ui.Edit) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(e.Text()))
	return n, err == nil
}

// sizeDialog asks for a width and a height in pixels. With ratio the one
// follows the other unless the user says otherwise. It reports false when
// the user cancels.
func (a *App) sizeDialog(title, hint string, ratio bool) (int, int, bool) {
	size := a.pic.Bounds().Size()
	height := 166
	if ratio {
		height = 196
	}
	wnd := newModal(a.wnd, ui.OptsModal().Title(title).Size(ui.Dpi(300, height)))
	// The hint has room for two lines.
	ui.NewStatic(wnd, ui.OptsStatic().Text(hint).Position(ui.Dpi(14, 12)).Size(ui.Dpi(272, 34)))
	label(wnd, "&Width:", 14, 56, 80)
	width := number(wnd, size.X, 100, 56)
	label(wnd, "pixels", 198, 56, 80)
	label(wnd, "&Height:", 14, 86, 80)
	high := number(wnd, size.Y, 100, 86)
	label(wnd, "pixels", 198, 86, 80)
	first(wnd, width)
	var keep *ui.CheckBox
	if ratio {
		keep = checkBox(wnd, "&Keep the shape of the picture", 14, 118, 272, true)
		// The one follows the other, and not the other the one again.
		busy := false
		follow := func(from, to *ui.Edit, of, in int) func() {
			return func() {
				if n, ok := typedNumber(from); ok && !busy && keep.IsChecked() && n > 0 {
					busy = true
					to.SetText(strconv.Itoa(max(1, int(math.Round(float64(n)*float64(in)/float64(of))))))
					busy = false
				}
			}
		}
		width.On().EnChange(follow(width, high, size.X, size.Y))
		high.On().EnChange(follow(high, width, size.Y, size.X))
	}
	w, h, done := 0, 0, false
	ok, _ := okCancel(wnd, 98, height-40)
	ok.On().BnClicked(func() {
		var ok1, ok2 bool
		w, ok1 = typedNumber(width)
		h, ok2 = typedNumber(high)
		switch {
		case !ok1 || !ok2 || w < 1 || h < 1 || w >= 1<<15 || h >= 1<<15:
			wnd.Hwnd().MessageBox("Type a width and a height of 1 to 32767 pixels.", appName, co.MB_ICONEXCLAMATION)
		case w*h > paint.MaxPixels:
			wnd.Hwnd().MessageBox("That is more pixels than a picture can have.", appName, co.MB_ICONEXCLAMATION)
		default:
			done = true
			closeModal(wnd)
		}
	})
	wnd.ShowModal()
	return w, h, done
}

// scaleDialog makes the picture, with all that is on it, larger or
// smaller.
func (a *App) scaleDialog() {
	a.view.settle()
	w, h, ok := a.sizeDialog("Resize", "The picture is made larger or smaller, with all that is on it.", true)
	if !ok {
		return
	}
	restore := waitCursor()
	scaled := a.pic.Scale(w, h)
	restore()
	if scaled {
		a.view.unmark()
		a.changed()
	}
}

// canvasDialog gives the picture another size: more of it at the right
// and at the bottom, in colour 2, or less.
func (a *App) canvasDialog() {
	a.view.settle()
	w, h, ok := a.sizeDialog("Canvas Size", "The picture gets room, or loses it, at the right and at the bottom.", false)
	if ok && a.pic.Resize(w, h, a.color2()) {
		a.view.unmark()
		a.changed()
	}
}

// stepNumber asks for the number of the step that is selected. The other
// steps make room for it.
func (a *App) stepNumber() {
	v := a.view
	v.settle()
	o := v.selected()
	if o == nil || o.Kind != paint.Step {
		return
	}
	steps := 0
	for _, other := range a.pic.Objects() {
		if other.Kind == paint.Step {
			steps++
		}
	}
	wnd := newModal(a.wnd, ui.OptsModal().Title("Step Number").Size(ui.Dpi(300, 122)))
	label(wnd, "&Number:", 14, 14, 80)
	box := number(wnd, o.Step, 100, 14)
	first(wnd, box)
	label(wnd, "The steps after it get the next numbers.", 14, 46, 272)
	n, done := 0, false
	ok, _ := okCancel(wnd, 98, 82)
	ok.On().BnClicked(func() {
		var typed bool
		if n, typed = typedNumber(box); !typed || n < 1 || n > max(steps, 999) {
			wnd.Hwnd().MessageBox("Type a number of 1 or more.", appName, co.MB_ICONEXCLAMATION)
			return
		}
		done = true
		closeModal(wnd)
	})
	wnd.ShowModal()
	if i := v.index(); done && i >= 0 && n != o.Step {
		a.pic.SetStep(i, n)
		v.sel = a.pic.Object(i)
		a.changed()
	}
}

// editColor lets colour 1 or colour 2 be made in the dialog of Windows.
func (a *App) editColor(number int) {
	current := a.color1()
	if number == 2 {
		current = a.color2()
	}
	custom := a.customColors()
	cc := struct {
		size     uint32
		owner    uintptr
		instance uintptr
		result   uint32
		custom   *uint32
		flags    uint32
		custData uintptr
		hook     uintptr
		template *uint16
	}{owner: uintptr(a.wnd.Hwnd()), result: colorRef(current.R, current.G, current.B), custom: &custom[0],
		flags: 0x0001 | 0x0002} // CC_RGBINIT | CC_FULLOPEN
	cc.size = uint32(unsafe.Sizeof(cc))
	r, _, _ := procChooseColorW.Call(uintptr(unsafe.Pointer(&cc)))
	a.keepCustomColors(custom)
	if r == 0 {
		a.keepSettings()
		return
	}
	a.setColor(number, color.RGBA{uint8(cc.result), uint8(cc.result >> 8), uint8(cc.result >> 16), 0xFF})
}

// chooseFont lets the font of a text be chosen in the dialog of Windows:
// of the text that is selected, and of those that are made after it.
func (a *App) chooseFont() {
	font := a.textFont()
	if o := a.view.selected(); o != nil && o.Lettered() {
		font = o.Font
	}
	// The dialog counts in points of the screen; the picture has 96 pixels
	// to the inch.
	screen := ui.DpiY(96)
	lf := logFont{Height: -int32(font.Size * screen / 96), Weight: 400, CharSet: 1} // DEFAULT_CHARSET
	if font.Bold {
		lf.Weight = 700
	}
	if font.Italic {
		lf.Italic = 1
	}
	name, _ := syscall.UTF16FromString(font.Name)
	copy(lf.FaceName[:31], name)
	cf := struct {
		size      uint32
		owner     uintptr
		hdc       uintptr
		logFont   *logFont
		pointSize int32
		flags     uint32
		color     uint32
		custData  uintptr
		hook      uintptr
		template  *uint16
		instance  uintptr
		style     *uint16
		fontType  uint16
		_         uint16
		sizeMin   int32
		sizeMax   int32
	}{owner: uintptr(a.wnd.Hwnd()), logFont: &lf, sizeMin: 5, sizeMax: 300,
		flags: 0x00000001 | 0x00000040 | 0x00002000 | 0x01000000} // CF_SCREENFONTS | CF_INITTOLOGFONTSTRUCT | CF_LIMITSIZE | CF_NOVERTFONTS
	cf.size = uint32(unsafe.Sizeof(cf))
	if r, _, _ := procChooseFontW.Call(uintptr(unsafe.Pointer(&cf))); r == 0 {
		return
	}
	font = paint.Font{
		Name:   syscall.UTF16ToString(lf.FaceName[:]),
		Size:   max(6, min(400, int(math.Round(float64(cf.pointSize)*96/720)))),
		Bold:   lf.Weight >= 600,
		Italic: lf.Italic != 0,
	}
	a.cfg.Font, a.cfg.FontSize, a.cfg.Bold, a.cfg.Italic = font.Name, font.Size, font.Bold, font.Italic
	a.keepSettings()
	if o := a.view.selected(); o != nil && (o.Lettered() || o.Kind == paint.Step) {
		a.restyle(func(n *paint.Object) {
			if n.Kind == paint.Step {
				n.Font.Name = font.Name // its size goes with its circle
			} else {
				n.Font = font
			}
		})
	}
}
