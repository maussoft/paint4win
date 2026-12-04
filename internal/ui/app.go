//go:build windows

package ui

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unsafe"

	"github.com/mevdschee/paint4win/internal/config"
	"github.com/mevdschee/paint4win/internal/paint"
	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
)

const (
	appName  = "paint4win"
	repoURL  = "https://github.com/mevdschee/paint4win"
	author   = "Maurits van der Schee"
	untitled = "Untitled"
	iconId   = 1 // RT_GROUP_ICON "#1" in winres/winres.json

	windowClass = "paint4win"

	// The size of a new picture, at 96 dots per inch.
	newWidth, newHeight = 800, 500
)

// tool is what the mouse does on the picture.
type tool int

const (
	toolSelect tool = iota
	toolPencil
	toolBrush
	toolEraser
	toolFill
	toolPicker
	toolLine
	toolArrow
	toolRect
	toolEllipse
	toolText
	toolCallout
	toolStep
	toolHighlight
	toolHide
	toolCount
)

// The tools: what they are called in the menu, the key that chooses them,
// their icon and what the toolbar tells about them.
var tools = [toolCount]struct{ menu, key, icon, tip string }{
	toolSelect:    {"&Select", "S", "cursor", "move or change an object, or mark a part of the picture"},
	toolPencil:    {"&Pencil", "P", "edit", "a thin line of sharp pixels"},
	toolBrush:     {"&Brush", "B", "paint_brush", "a thick, round line with a smooth edge"},
	toolEraser:    {"&Eraser", "E", "eraser", "paints with color 2"},
	toolFill:      {"&Fill", "F", "paint_bucket", "colors an object, or a part of the picture"},
	toolPicker:    {"P&ick Color", "I", "eyedropper", "takes a color from the picture"},
	toolLine:      {"&Line", "L", "line", "a straight line"},
	toolArrow:     {"&Arrow", "A", "arrow_up_right", "a line that points at something"},
	toolRect:      {"&Rectangle", "R", "rectangle_landscape", "a box"},
	toolEllipse:   {"Ellipse", "O", "oval", "an oval or a circle"},
	toolText:      {"&Text", "T", "text_t", "click and type"},
	toolCallout:   {"&Callout", "C", "comment", "a text in a balloon that points at something"},
	toolStep:      {"Step &Number", "N", "number_circle_1", "the next number in a circle"},
	toolHighlight: {"&Highlight", "H", "highlight", "colors a box as a marker does"},
	toolHide:      {"Hi&de", "D", "eye_off", "makes a box unreadable, for good"},
}

// toolName is the name of a tool without the mark of its letter in the
// menu.
func toolName(t tool) string { return strings.ReplaceAll(tools[t].menu, "&", "") }

// The kind of object that a tool makes.
var toolKinds = map[tool]paint.Kind{
	toolLine: paint.Line, toolArrow: paint.Arrow, toolRect: paint.Rect, toolEllipse: paint.Ellipse,
	toolText: paint.Text, toolCallout: paint.Callout, toolStep: paint.Step, toolHighlight: paint.Highlight,
}

// Menu, toolbar and accelerator commands. The tools, the widths of a line,
// the colours of a highlight and the ways to hide follow each other, as
// their menus need.
const (
	cmdNew uint16 = 0x9000 + iota
	cmdOpen
	cmdSave
	cmdSaveAs
	cmdExit
	cmdUndo
	cmdRedo
	cmdCut
	cmdCopy
	cmdCopyPicture
	cmdPaste
	cmdDelete
	cmdSelectAll
	cmdEditText
	cmdStepNumber
	cmdRaise
	cmdLower
	cmdMerge
	cmdMergeAll
	cmdZoomIn
	cmdZoomOut
	cmdZoomReset
	cmdScale
	cmdCanvasSize
	cmdCrop
	cmdTurnRight
	cmdTurnLeft
	cmdTurnOver
	cmdFlipAcross
	cmdFlipDown
	cmdFilled
	cmdFont
	cmdEditColors
	cmdSwapColors
	cmdHelp
	cmdUpdate
	cmdAbout
	cmdCancel
	cmdSize                               // the menu of the Size button
	cmdToolFirst                          // as many as there are tools
	cmdWidthFirst     = cmdToolFirst + 32 // as many as config.Widths
	cmdHighlightFirst = cmdWidthFirst + 16
	cmdHideFirst      = cmdHighlightFirst + 8
	cmdLast           = cmdHideFirst + 8
)

// The commands of which one is chosen, and has a dot in its menu: the first
// and the last of each.
var chosenOf = [][2]uint16{
	{cmdToolFirst, cmdToolFirst + uint16(toolCount) - 1},
	{cmdWidthFirst, cmdWidthFirst + uint16(len(config.Widths)) - 1},
	{cmdHighlightFirst, cmdHighlightFirst + uint16(len(config.Highlights)) - 1},
	{cmdHideFirst, cmdHideFirst + uint16(len(config.Hides)) - 1},
}

// The colours of a highlight. They are light: a highlight takes away what
// its colour does not have, and text under a dark one is hard to read.
var highlightColors = map[string]color.RGBA{
	config.HighlightYellow: {0xFF, 0xFF, 0x00, 0xFF},
	config.HighlightGreen:  {0x7F, 0xFF, 0x00, 0xFF},
	config.HighlightBlue:   {0x4D, 0xD2, 0xFF, 0xFF},
	config.HighlightPink:   {0xFF, 0x66, 0xCC, 0xFF},
	config.HighlightOrange: {0xFF, 0xA0, 0x20, 0xFF},
}

// The ways to hide.
var hidings = map[string]paint.Hiding{
	config.HidePixelate: paint.Pixelate, config.HideBlur: paint.Blur, config.HideBlackOut: paint.BlackOut,
}

// white is the colour of a new picture.
var white = color.RGBA{0xFF, 0xFF, 0xFF, 0xFF}

// Options are the command line arguments.
type Options struct {
	Path  string // the file to open
	Stdin bool   // open the picture that comes in on the standard input
	Demo  bool   // open with a picture that is made up, and keep no settings
}

// App is the main window with its picture.
type App struct {
	wnd     *ui.Main
	bar     *Toolbar
	view    *Canvas
	foot    *ColorBar
	menu    win.HMENU
	cfg     *config.Settings
	cfgDir  string
	version string
	opts    Options

	pic   *paint.Picture
	dirty bool   // the picture is not saved as it is
	path  string // the file of the picture, empty for a new one
	tool  tool
	back  tool // the tool to go back to when a colour is picked
	typer *typesetter

	dpi   int     // of the screen the window is on
	font  uintptr // of the toolbar and of the bar with the colours
	title string
}

// wmStart runs once the window is up.
const wmStart = co.WM(wmUser + 100)

// Run shows the main window and returns the exit code.
func Run(version string, opts Options) int {
	a := &App{version: version, opts: opts, dpi: 96, tool: toolPencil}
	a.cfgDir, _ = config.Dir()
	a.cfg = config.Default()
	if !opts.Demo {
		a.cfg = config.Load(a.cfgDir)
	}
	initTheme()
	initClipboard()
	a.typer = newTypesetter()
	a.pic = paint.Blank(newWidth, newHeight, white, a.typer)

	a.menu = buildMenu()
	a.wnd = ui.NewMain(ui.OptsMain().
		ClassName(windowClass).
		Title(untitled + " - " + appName).
		ClassIconId(iconId).
		ClassBrush(win.HBRUSH(0)).
		Menu(a.menu).
		AccelTable(accelerators()).
		Size(ui.Dpi(1000, 700)).
		ProcessDlgMsgs(false). // the keys are for the picture and for the text that is typed
		CmdShow(a.showCommand()).
		Style(co.WS_OVERLAPPEDWINDOW | co.WS_CLIPCHILDREN))
	a.bar = newToolbar(a.wnd, a)
	a.view = newCanvas(a.wnd, a)
	a.foot = newColorBar(a.wnd, a)
	a.events()
	return a.wnd.RunAsMain()
}

// menuOf makes a menu of items: a command and its text, a menu and its
// text, or nil for a line.
func menuOf(items ...any) win.HMENU {
	m, _ := win.CreatePopupMenu()
	for i := 0; i < len(items); i++ {
		switch item := items[i].(type) {
		case uint16:
			i++
			appendMenu(m, mfString, uintptr(item), items[i].(string))
		case win.HMENU:
			i++
			appendMenu(m, mfPopup, uintptr(item), items[i].(string))
		default:
			appendMenu(m, mfSeparator, 0, "")
		}
	}
	return m
}

// sizeMenu is the menu of the widths of a line, in the Tools menu and
// under the Size button.
func sizeMenu() win.HMENU {
	var items []any
	for i, w := range config.Widths {
		items = append(items, cmdWidthFirst+uint16(i), fmt.Sprintf("%d px", w))
	}
	return menuOf(items...)
}

// highlightMenu is the menu of the colours of a highlight, in the Tools
// menu and under the Highlight button.
func highlightMenu() win.HMENU {
	return menuOf(
		cmdHighlightFirst+0, "&Yellow Highlight",
		cmdHighlightFirst+1, "&Green Highlight",
		cmdHighlightFirst+2, "&Blue Highlight",
		cmdHighlightFirst+3, "&Pink Highlight",
		cmdHighlightFirst+4, "&Orange Highlight")
}

// hideMenu is the menu of the ways to hide, in the Tools menu and under
// the Hide button.
func hideMenu() win.HMENU {
	return menuOf(
		cmdHideFirst+0, "&Pixelate",
		cmdHideFirst+1, "&Blur",
		cmdHideFirst+2, "Black &Out")
}

func buildMenu() win.HMENU {
	bar, _ := win.CreateMenu()
	appendMenu(bar, mfPopup, uintptr(menuOf(
		cmdNew, "&New\tCtrl+N",
		cmdOpen, "&Open...\tCtrl+O",
		cmdSave, "&Save\tCtrl+S",
		cmdSaveAs, "Save &As...\tCtrl+Shift+S",
		nil,
		cmdExit, "E&xit")), "&File")
	appendMenu(bar, mfPopup, uintptr(menuOf(
		cmdUndo, "&Undo\tCtrl+Z",
		cmdRedo, "&Redo\tCtrl+Y",
		nil,
		cmdCut, "Cu&t\tCtrl+X",
		cmdCopy, "&Copy\tCtrl+C",
		cmdCopyPicture, "Copy P&icture\tCtrl+Shift+C",
		cmdPaste, "&Paste\tCtrl+V",
		cmdDelete, "&Delete\tDel",
		nil,
		cmdSelectAll, "Select &All\tCtrl+A",
		nil,
		cmdEditText, "&Edit Text\tEnter",
		cmdStepNumber, "Step &Number...",
		cmdRaise, "Bring to &Front",
		cmdLower, "Send to &Back",
		cmdMerge, "&Merge into Picture")), "&Edit")
	appendMenu(bar, mfPopup, uintptr(menuOf(
		cmdZoomIn, "Zoom &In\tCtrl+Plus",
		cmdZoomOut, "Zoom &Out\tCtrl+Minus",
		cmdZoomReset, "&Actual Size\tCtrl+0")), "&View")
	appendMenu(bar, mfPopup, uintptr(menuOf(
		cmdScale, "&Resize...",
		cmdCanvasSize, "Canvas &Size...",
		cmdCrop, "&Crop\tCtrl+Shift+X",
		nil,
		cmdTurnRight, "Rotate Rig&ht",
		cmdTurnLeft, "Rotate &Left",
		cmdTurnOver, "Rotate &180°",
		cmdFlipAcross, "Flip Hori&zontal",
		cmdFlipDown, "Flip &Vertical",
		nil,
		cmdMergeAll, "&Merge All Objects into Picture")), "&Image")
	items := make([]any, 0, 2*toolCount+16)
	for t := toolSelect; t < toolCount; t++ {
		switch t {
		case toolLine:
			items = append(items, nil)
			fallthrough
		default:
			items = append(items, cmdToolFirst+uint16(t), tools[t].menu+"\t"+tools[t].key)
		case toolHighlight:
			items = append(items, highlightMenu(), tools[t].menu)
		case toolHide:
			items = append(items, hideMenu(), tools[t].menu)
		}
	}
	items = append(items, nil,
		sizeMenu(), "Si&ze",
		cmdFilled, "Filled Shapes",
		cmdFont, "F&ont...",
		nil,
		cmdEditColors, "Edit Colors...",
		cmdSwapColors, "S&wap Colors\tX")
	appendMenu(bar, mfPopup, uintptr(menuOf(items...)), "&Tools")
	appendMenu(bar, mfPopup, uintptr(menuOf(
		cmdHelp, "View &Help\tF1",
		cmdUpdate, "Check for &Updates...",
		nil,
		cmdAbout, "&About "+appName)), "&Help")
	return bar
}

func accelerators() win.HACCEL {
	const (
		key   = co.ACCELF_VIRTKEY
		ctrl  = co.ACCELF_VIRTKEY | co.ACCELF_CONTROL
		shift = co.ACCELF_VIRTKEY | co.ACCELF_CONTROL | co.ACCELF_SHIFT
	)
	// Keys without Ctrl are left to the picture, so they can be typed in a
	// text: see Canvas.key.
	h, _ := win.CreateAcceleratorTable(
		win.ACCEL{FVirt: ctrl, Key: co.VK('N'), Cmd: cmdNew},
		win.ACCEL{FVirt: ctrl, Key: co.VK('O'), Cmd: cmdOpen},
		win.ACCEL{FVirt: ctrl, Key: co.VK('S'), Cmd: cmdSave},
		win.ACCEL{FVirt: shift, Key: co.VK('S'), Cmd: cmdSaveAs},
		win.ACCEL{FVirt: ctrl, Key: co.VK('W'), Cmd: cmdExit},
		win.ACCEL{FVirt: ctrl, Key: co.VK('Z'), Cmd: cmdUndo},
		win.ACCEL{FVirt: ctrl, Key: co.VK('Y'), Cmd: cmdRedo},
		win.ACCEL{FVirt: shift, Key: co.VK('Z'), Cmd: cmdRedo},
		win.ACCEL{FVirt: ctrl, Key: co.VK('X'), Cmd: cmdCut},
		win.ACCEL{FVirt: ctrl, Key: co.VK('C'), Cmd: cmdCopy},
		win.ACCEL{FVirt: shift, Key: co.VK('C'), Cmd: cmdCopyPicture},
		win.ACCEL{FVirt: ctrl, Key: co.VK('V'), Cmd: cmdPaste},
		win.ACCEL{FVirt: ctrl, Key: co.VK('A'), Cmd: cmdSelectAll},
		win.ACCEL{FVirt: shift, Key: co.VK('X'), Cmd: cmdCrop},
		win.ACCEL{FVirt: ctrl, Key: co.VK_OEM_PLUS, Cmd: cmdZoomIn},
		win.ACCEL{FVirt: ctrl, Key: co.VK_ADD, Cmd: cmdZoomIn},
		win.ACCEL{FVirt: ctrl, Key: co.VK_OEM_MINUS, Cmd: cmdZoomOut},
		win.ACCEL{FVirt: ctrl, Key: co.VK_SUBTRACT, Cmd: cmdZoomOut},
		win.ACCEL{FVirt: ctrl, Key: co.VK('0'), Cmd: cmdZoomReset},
		win.ACCEL{FVirt: ctrl, Key: co.VK_NUMPAD0, Cmd: cmdZoomReset},
		win.ACCEL{FVirt: key, Key: co.VK_ESCAPE, Cmd: cmdCancel},
		win.ACCEL{FVirt: key, Key: co.VK_F1, Cmd: cmdHelp},
	)
	return h
}

func (a *App) events() {
	on := a.wnd.On()
	on.WmCreate(func(_ ui.WmCreate) int {
		a.setDpi(a.wnd.Hwnd().GetDpiForWindow())
		a.restoreWindow()
		procDragAcceptFiles.Call(uintptr(a.wnd.Hwnd()), 1)
		a.applyTheme()
		a.view.Show()
		a.update()
		// What the command line asks for is done once the window is up.
		a.wnd.Hwnd().PostMessage(wmStart, 0, 0)
		return 0
	})
	on.Wm(wmStart, func(_ ui.Wm) uintptr {
		a.view.Hwnd().SetFocus()
		switch {
		case a.opts.Demo:
			a.demo()
		case a.opts.Path != "":
			a.open(a.opts.Path)
		case a.opts.Stdin:
			a.openStdin()
		}
		return 0
	})
	on.WmSize(func(p ui.WmSize) {
		if p.Request() != co.SIZE_REQ_MINIMIZED {
			a.layout()
		}
	})
	on.WmEraseBkgnd(func(_ ui.WmEraseBkgnd) int { return 1 }) // the bars and the picture fill the window
	on.WmSetFocus(func(_ ui.WmSetFocus) { a.view.focus() })
	on.WmClose(func() {
		a.view.settle()
		if !a.confirmSave() {
			return
		}
		a.saveSettings()
		a.wnd.Hwnd().DestroyWindow()
	})
	on.WmDestroy(func() {
		deleteObject(a.font)
		clearIcons()
		a.typer.free()
	})
	on.Wm(co.WM_QUERYENDSESSION, func(_ ui.Wm) uintptr {
		a.saveSettings()
		return 1
	})
	on.Wm(co.WM_INITMENUPOPUP, func(p ui.Wm) uintptr {
		a.enableCommands(win.HMENU(p.WParam)) // the menu that opens
		return 0
	})
	on.WmGetMinMaxInfo(func(p ui.WmGetMinMaxInfo) {
		w, h := a.frameSize()
		p.Info().PtMinTrackSize = win.POINT{X: max(a.bar.Width(), a.foot.Width()) + w, Y: a.bar.Height() + a.foot.Height() + a.px(120) + h}
	})
	on.WmDropFiles(func(p ui.WmDropFiles) {
		files, err := p.HDrop().DragQueryFile()
		p.HDrop().DragFinish()
		if err != nil || len(files) == 0 {
			return
		}
		procSetForegroundWindow.Call(uintptr(a.wnd.Hwnd()))
		a.view.settle()
		if a.confirmSave() {
			a.open(files[0])
		}
	})
	// The window went to a screen with another scale.
	on.Wm(co.WM_DPICHANGED, func(p ui.Wm) uintptr {
		a.setDpi(int(p.WParam & 0xFFFF))
		rc := *(**win.RECT)(unsafe.Pointer(&p.LParam)) // the size for that scale
		a.wnd.Hwnd().SetWindowPos(0, win.POINT{X: rc.Left, Y: rc.Top},
			win.SIZE{Cx: rc.Right - rc.Left, Cy: rc.Bottom - rc.Top}, co.SWP_NOZORDER|co.SWP_NOACTIVATE)
		return 0
	})
	for _, msg := range []co.WM{wmSettingChange, co.WM_SYSCOLORCHANGE, co.WM_THEMECHANGED} {
		on.Wm(msg, func(p ui.Wm) uintptr {
			if loadTheme() || p.Msg != wmSettingChange {
				a.applyTheme()
				a.layout() // the line above the toolbar comes and goes
			}
			return a.wnd.Hwnd().DefWindowProc(p.Msg, p.WParam, p.LParam)
		})
	}
	a.menuBarEvents()

	for id := cmdNew; id <= cmdLast; id++ {
		on.WmCommandAccelMenu(id, func() { a.command(id) })
	}
}

// command runs a command of the menu, the toolbar or a key, when the state
// of the window allows it: a key can ask for what its menu item does not
// offer now.
func (a *App) command(id uint16) {
	// While a text is typed the keys of the clipboard are for that text.
	if a.view.typing() && a.view.typed(id) {
		return
	}
	if !a.allowed(id) {
		return
	}
	switch {
	case id >= cmdToolFirst && id < cmdToolFirst+uint16(toolCount):
		a.setTool(tool(id - cmdToolFirst))
		return
	case id >= cmdWidthFirst && int(id-cmdWidthFirst) < len(config.Widths):
		a.setWidth(config.Widths[id-cmdWidthFirst])
		return
	case id >= cmdHighlightFirst && int(id-cmdHighlightFirst) < len(config.Highlights):
		a.cfg.Highlight = config.Highlights[id-cmdHighlightFirst]
		a.keepSettings()
		if o := a.view.selected(); o != nil && o.Kind == paint.Highlight {
			a.restyle(func(n *paint.Object) { n.Ink = a.highlightColor() })
		} else {
			a.setTool(toolHighlight)
		}
		invalidate(a.bar.Hwnd())
		return
	case id >= cmdHideFirst && int(id-cmdHideFirst) < len(config.Hides):
		a.cfg.Hide = config.Hides[id-cmdHideFirst]
		a.keepSettings()
		a.setTool(toolHide)
		return
	}
	v := a.view
	switch id {
	case cmdNew:
		a.newFile()
	case cmdOpen:
		a.openDialog()
	case cmdSave:
		a.save()
	case cmdSaveAs:
		a.saveAs()
	case cmdExit:
		a.wnd.Hwnd().PostMessage(co.WM_CLOSE, 0, 0)
	case cmdUndo:
		v.settle()
		if a.pic.Undo() {
			a.changed()
		}
	case cmdRedo:
		v.settle()
		if a.pic.Redo() {
			a.changed()
		}
	case cmdCut:
		a.cut()
	case cmdCopy:
		a.copy()
	case cmdCopyPicture:
		v.settle()
		a.copyPicture()
	case cmdPaste:
		a.paste()
	case cmdDelete:
		v.delete()
	case cmdSelectAll:
		a.setTool(toolSelect)
		v.mark(a.pic.Bounds())
	case cmdEditText:
		v.editText()
	case cmdStepNumber:
		a.stepNumber()
	case cmdRaise:
		if i := v.index(); i >= 0 {
			a.pic.Raise(i)
			a.changed()
		}
	case cmdLower:
		if i := v.index(); i >= 0 {
			a.pic.Lower(i)
			a.changed()
		}
	case cmdMerge:
		if i := v.index(); i >= 0 && a.pic.Merge(i) {
			a.changed()
		}
	case cmdMergeAll:
		v.settle()
		if a.pic.MergeAll() {
			a.changed()
		}
	case cmdZoomIn:
		v.zoomBy(1, nil)
	case cmdZoomOut:
		v.zoomBy(-1, nil)
	case cmdZoomReset:
		v.setZoom(zoomActual, nil)
	case cmdScale:
		a.scaleDialog()
	case cmdCanvasSize:
		a.canvasDialog()
	case cmdCrop:
		v.crop()
	case cmdTurnRight, cmdTurnLeft, cmdTurnOver, cmdFlipAcross, cmdFlipDown:
		v.settle()
		v.unmark()
		restore := waitCursor()
		switch id {
		case cmdTurnRight:
			a.pic.Turn(1)
		case cmdTurnLeft:
			a.pic.Turn(3)
		case cmdTurnOver:
			a.pic.Turn(2)
		default:
			a.pic.Flip(id == cmdFlipDown)
		}
		restore()
		a.changed()
	case cmdFilled:
		a.cfg.Filled = !a.filled()
		a.keepSettings()
		if o := v.selected(); o != nil && fillable(o) {
			a.restyle(func(n *paint.Object) {
				n.Fill = color.RGBA{}
				if a.cfg.Filled {
					n.Fill = a.color2()
				}
			})
		}
		invalidate(a.bar.Hwnd())
	case cmdFont:
		a.chooseFont()
	case cmdEditColors:
		a.editColor(1)
	case cmdSwapColors:
		a.cfg.Color1, a.cfg.Color2 = a.cfg.Color2, a.cfg.Color1
		a.keepSettings()
		invalidate(a.foot.Hwnd())
	case cmdCancel:
		v.cancel()
	case cmdSize:
		a.bar.Drop(id)
	case cmdHelp:
		shellOpen(a.wnd.Hwnd(), repoURL+"#readme")
	case cmdUpdate:
		a.checkForUpdates()
	case cmdAbout:
		showAbout(a)
	}
}

// fillable tells that an object can have an inside or not.
func fillable(o *paint.Object) bool {
	return o.Kind == paint.Rect || o.Kind == paint.Ellipse || o.Kind == paint.Text
}

// filled tells that shapes are filled, as the button in the toolbar shows:
// whether the object that is selected has an inside, and without one that
// can have it, what was chosen last. A new shape gets what the button shows.
func (a *App) filled() bool {
	if o := a.view.selected(); o != nil && fillable(o) {
		return o.Fill.A != 0
	}
	return a.cfg.Filled
}

// lined tells that an object has a line of a width.
func lined(o *paint.Object) bool {
	switch o.Kind {
	case paint.Line, paint.Arrow, paint.Rect, paint.Ellipse, paint.Callout:
		return true
	}
	return false
}

// allowed tells whether a command can run in the state of the window.
func (a *App) allowed(id uint16) bool {
	v := a.view
	o := v.selected()
	switch id {
	case cmdUndo:
		return a.pic.CanUndo() || v.typing()
	case cmdRedo:
		return a.pic.CanRedo() && !v.typing()
	case cmdCut, cmdDelete:
		return o != nil || v.marked() || v.typing()
	case cmdPaste:
		return canPaste()
	case cmdEditText:
		return o != nil && o.Lettered()
	case cmdStepNumber:
		return o != nil && o.Kind == paint.Step
	case cmdRaise, cmdLower, cmdMerge:
		return o != nil && !v.typing()
	case cmdMergeAll:
		return len(a.pic.Objects()) > 0
	case cmdCrop:
		return v.marked() || (o != nil && o.Kind != paint.Line && o.Kind != paint.Arrow)
	case cmdZoomIn:
		return v.zoom < len(zooms)-1
	case cmdZoomOut:
		return v.zoom > 0
	}
	return true
}

// checked tells whether a command shows as being on: the tool that the
// mouse has, and what is chosen in a menu.
func (a *App) checked(id uint16) bool {
	switch {
	case id == cmdFilled:
		return a.filled()
	case id >= cmdToolFirst && id < cmdToolFirst+uint16(toolCount):
		return tool(id-cmdToolFirst) == a.tool
	case id >= cmdWidthFirst && int(id-cmdWidthFirst) < len(config.Widths):
		return config.Widths[id-cmdWidthFirst] == a.width()
	case id >= cmdHighlightFirst && int(id-cmdHighlightFirst) < len(config.Highlights):
		return config.Highlights[id-cmdHighlightFirst] == a.cfg.Highlight
	case id >= cmdHideFirst && int(id-cmdHideFirst) < len(config.Hides):
		return config.Hides[id-cmdHideFirst] == a.cfg.Hide
	}
	return false
}

// enableCommands greys the items of a menu that cannot run now and puts a
// mark at those that are on.
func (a *App) enableCommands(menu win.HMENU) {
	for id := cmdNew; id <= cmdLast; id++ {
		flags := uintptr(mfGrayed)
		if a.allowed(id) {
			flags = 0
		}
		procEnableMenuItem.Call(uintptr(menu), uintptr(id), flags)
		flags = 0
		if a.checked(id) {
			flags = mfChecked
		}
		procCheckMenuItem.Call(uintptr(menu), uintptr(id), flags)
	}
	// What is chosen of several, with a dot.
	for _, of := range chosenOf {
		for id := of[0]; id <= of[1]; id++ {
			if a.checked(id) {
				procCheckMenuRadioItem.Call(uintptr(menu), uintptr(of[0]), uintptr(of[1]), uintptr(id), 0)
			}
		}
	}
}

// dropMenu shows the menu of a toolbar button under it, and returns the
// command that is chosen, 0 for none.
func (a *App) dropMenu(id uint16, at win.POINT) uint16 {
	var menu win.HMENU
	switch id {
	case cmdSize:
		menu = sizeMenu()
	case cmdToolFirst + uint16(toolHighlight):
		menu = highlightMenu()
	case cmdToolFirst + uint16(toolHide):
		menu = hideMenu()
	default:
		return 0
	}
	defer menu.DestroyMenu()
	a.enableCommands(menu)
	cmd, _ := menu.TrackPopupMenu(co.TPM_RETURNCMD, int(at.X), int(at.Y), a.wnd.Hwnd())
	return uint16(cmd)
}

// contextMenu shows the menu of the picture, which the right mouse button
// asks for when the tool is Select, at a place on the screen, and runs
// what is chosen.
func (a *App) contextMenu(at win.POINT) {
	items := []any{
		cmdCut, "Cu&t\tCtrl+X",
		cmdCopy, "&Copy\tCtrl+C",
		cmdCopyPicture, "Copy P&icture\tCtrl+Shift+C",
		cmdPaste, "&Paste\tCtrl+V",
		cmdDelete, "&Delete\tDel",
	}
	switch o := a.view.selected(); {
	case o != nil:
		items = append(items, nil)
		if o.Lettered() {
			items = append(items, cmdEditText, "&Edit Text\tEnter")
		}
		if o.Kind == paint.Step {
			items = append(items, cmdStepNumber, "Step &Number...")
		}
		items = append(items,
			cmdRaise, "Bring to &Front",
			cmdLower, "Send to &Back",
			cmdMerge, "&Merge into Picture")
		if a.allowed(cmdCrop) {
			items = append(items, nil, cmdCrop, "C&rop\tCtrl+Shift+X")
		}
	case a.view.marked():
		items = append(items, nil, cmdCrop, "C&rop\tCtrl+Shift+X")
	default:
		items = append(items, nil, cmdSelectAll, "Select &All\tCtrl+A")
	}
	menu := menuOf(items...)
	a.enableCommands(menu)
	cmd, _ := menu.TrackPopupMenu(co.TPM_RETURNCMD|co.TPM_RIGHTBUTTON, int(at.X), int(at.Y), a.wnd.Hwnd())
	menu.DestroyMenu()
	if cmd != 0 {
		a.command(uint16(cmd))
	}
}

// ---- the picture ----

// setPicture makes another picture the picture of the window.
func (a *App) setPicture(p *paint.Picture, path string) {
	a.view.drop()
	a.pic, a.path, a.dirty = p, path, false
	a.view.Show()
	a.update()
}

// changed shows the picture after something changed on it.
func (a *App) changed() {
	a.dirty = true
	a.view.refresh()
	a.update()
}

func (a *App) setTool(t tool) {
	a.view.settle()
	if t != a.tool {
		a.back, a.tool = a.tool, t
		// An object stays selected under the tools that make objects, to
		// pull at it some more. The others have nothing to do with it.
		if _, makes := toolKinds[t]; !makes && t != toolSelect {
			a.view.deselect()
		}
		if t != toolSelect {
			a.view.unmark()
		}
	}
	a.view.refresh()
	a.bar.Layout()
}

// color1 is the colour of lines and of text.
func (a *App) color1() color.RGBA {
	c, _ := config.Color(a.cfg.Color1)
	return c
}

// color2 is the colour of what is inside a shape, and of the eraser.
func (a *App) color2() color.RGBA {
	c, _ := config.Color(a.cfg.Color2)
	return c
}

// setColor chooses colour 1 or colour 2. The object that is selected gets
// it: its line or its text for colour 1, and what is inside it for colour
// 2, when it has an inside.
func (a *App) setColor(number int, c color.RGBA) {
	c.A = 0xFF
	if number == 1 {
		a.cfg.Color1 = config.ColorText(c)
	} else {
		a.cfg.Color2 = config.ColorText(c)
	}
	a.keepSettings()
	invalidate(a.foot.Hwnd())
	o := a.view.selected()
	switch {
	case o == nil || o.Kind == paint.Image:
	case number == 1:
		a.restyle(func(n *paint.Object) { n.Ink = c })
	case o.Fill.A != 0:
		a.restyle(func(n *paint.Object) { n.Fill = c })
	}
}

// pick takes a colour from the picture as colour 1, or as colour 2 with
// second, and goes back to the tool of before: a colour is picked to draw
// with.
func (a *App) pick(c color.RGBA, second bool) {
	c.A = 0xFF
	if second {
		a.cfg.Color2 = config.ColorText(c)
	} else {
		a.cfg.Color1 = config.ColorText(c)
	}
	a.keepSettings()
	if a.back != toolPicker {
		a.setTool(a.back)
	}
	a.update()
}

// stepWidth makes the line of the tool that is on a step wider or thinner.
func (a *App) stepWidth(wider bool) {
	i := slices.Index(config.Widths, a.width())
	if wider {
		i++
	} else {
		i--
	}
	if i >= 0 && i < len(config.Widths) {
		a.setWidth(config.Widths[i])
	}
}

// restyle changes the object that is selected.
func (a *App) restyle(change func(*paint.Object)) {
	o := a.view.selected()
	if o == nil {
		return
	}
	n := *o
	change(&n)
	a.view.set(&n)
	a.changed()
}

// width is the width of the line of the tool that is on.
func (a *App) width() int { return *a.widthOf(a.tool) }

// widthOf is where the width of a tool is kept. The pencil, the brush and
// the eraser each have their own, and the tools that make objects share
// one.
func (a *App) widthOf(t tool) *int {
	switch t {
	case toolPencil:
		return &a.cfg.Pencil
	case toolBrush:
		return &a.cfg.Brush
	case toolEraser:
		return &a.cfg.Eraser
	}
	return &a.cfg.Width
}

// setWidth chooses the width of the line of the tool that is on, and of
// the object that is selected.
func (a *App) setWidth(w int) {
	width := a.widthOf(a.tool)
	*width = w
	if width == &a.cfg.Width {
		if o := a.view.selected(); o != nil && lined(o) {
			a.restyle(func(n *paint.Object) { n.Width = w })
		}
	}
	a.keepSettings()
	a.bar.Layout()
}

// highlightColor is the colour of a highlight that is chosen.
func (a *App) highlightColor() color.RGBA { return highlightColors[a.cfg.Highlight] }

// textFont is the font of a new text.
func (a *App) textFont() paint.Font {
	return paint.Font{Name: a.cfg.Font, Size: a.cfg.FontSize, Bold: a.cfg.Bold, Italic: a.cfg.Italic}
}

// style gives a new object the colours, the width and the font that are
// chosen. With second it is drawn with the right mouse button, which has
// the colours the other way around.
func (a *App) style(o *paint.Object, second bool) *paint.Object {
	ink, inside := a.color1(), a.color2()
	if second {
		ink, inside = inside, ink
	}
	n := *o
	n.Ink, n.Width, n.Font = ink, a.cfg.Width, a.textFont()
	switch {
	case o.Kind == paint.Highlight:
		n.Ink = a.highlightColor()
	case o.Kind == paint.Callout, fillable(o) && a.filled():
		n.Fill = inside
	}
	if o.Kind == paint.Callout {
		n.Width = min(n.Width, 5) // a balloon with a thick line has no room for its text
	}
	return &n
}

// stepSize is the size of a new step, which goes with the size of the
// letters.
func (a *App) stepSize() int { return max(16, a.cfg.FontSize*3/2) }

// ---- window ----

// px is a size of 96 dots per inch at the scale of the window's screen.
func (a *App) px(n int) int32 { return int32(n * a.dpi / 96) }

// setDpi takes over the scale of the screen the window is on.
func (a *App) setDpi(dpi int) {
	if dpi < 96 {
		dpi = 96
	}
	a.dpi = dpi
	lf := messageFont() // at the scale of the main screen
	lf.Height = lf.Height * int32(dpi) / int32(ui.DpiY(96))
	old := a.font
	a.font = createFont(&lf)
	deleteObject(old)
	clearIcons()
	a.layout()
}

// layout places the toolbar, the picture and the bar with the colours.
func (a *App) layout() {
	h := a.wnd.Hwnd()
	if h == 0 || a.bar.Hwnd() == 0 || a.view.Hwnd() == 0 || a.foot.Hwnd() == 0 {
		return
	}
	rc, _ := h.GetClientRect()
	top, bottom := a.bar.Height(), a.foot.Height()
	move(a.bar.Hwnd(), 0, 0, rc.Right, top)
	move(a.view.Hwnd(), 0, top, rc.Right, rc.Bottom-top-bottom)
	move(a.foot.Hwnd(), 0, rc.Bottom-bottom, rc.Right, bottom)
	a.bar.Layout()
	a.foot.Layout()
}

// frameSize is what the window is wider and higher than what is in it:
// its borders, its title bar and its menu bar.
func (a *App) frameSize() (int32, int32) {
	h := a.wnd.Hwnd()
	wr, _ := h.GetWindowRect()
	cr, _ := h.GetClientRect()
	return wr.Right - wr.Left - cr.Right, wr.Bottom - wr.Top - cr.Bottom
}

// restoreWindow puts the window, which is still hidden, where it was.
func (a *App) restoreWindow() {
	h := a.wnd.Hwnd()
	wp, err := h.GetWindowPlacement()
	if err == nil && a.cfg.W >= 200 && a.cfg.H >= 120 {
		wp.RcNormalPosition = win.RECT{Left: int32(a.cfg.X), Top: int32(a.cfg.Y), Right: int32(a.cfg.X + a.cfg.W), Bottom: int32(a.cfg.Y + a.cfg.H)}
		wp.ShowCmd = co.SW_HIDE
		wp.SetLength()
		h.SetWindowPlacement(&wp) // moves it back on screen when needed
	} else {
		keepOnScreen(h)
	}
}

// showCommand tells how the window appears: as it was closed, unless a
// shortcut asks for minimized or maximized.
func (a *App) showCommand() co.SW {
	show := co.SW_SHOWNORMAL
	if a.cfg.Maximized {
		show = co.SW_SHOWMAXIMIZED
	}
	var si syscall.StartupInfo
	if syscall.GetStartupInfo(&si) == nil && si.Flags&1 != 0 { // STARTF_USESHOWWINDOW
		switch co.SW(si.ShowWindow) {
		case co.SW_SHOWMINIMIZED, co.SW_SHOWMAXIMIZED, co.SW_MINIMIZE, co.SW_SHOWMINNOACTIVE:
			show = co.SW(si.ShowWindow)
		}
	}
	return show
}

func (a *App) saveSettings() {
	h := a.wnd.Hwnd()
	if wp, err := h.GetWindowPlacement(); err == nil {
		rc := wp.RcNormalPosition
		a.cfg.X, a.cfg.Y = int(rc.Left), int(rc.Top)
		a.cfg.W, a.cfg.H = int(rc.Right-rc.Left), int(rc.Bottom-rc.Top)
		a.cfg.Maximized = h.IsZoomed()
	}
	a.keepSettings()
}

// keepSettings writes the settings to their file. The demo does not: it
// runs with the settings of a first run and leaves those of the user alone.
func (a *App) keepSettings() {
	if !a.opts.Demo {
		a.cfg.Save(a.cfgDir)
	}
}

// name is the name of the picture, without its folder.
func (a *App) name() string {
	if a.path == "" {
		return untitled
	}
	return filepath.Base(a.path)
}

// update refreshes the title and the bars, where they changed.
func (a *App) update() {
	title := a.name() + " - " + appName
	if title != a.title {
		a.title = title
		a.wnd.Hwnd().SetWindowText(title)
	}
	invalidate(a.bar.Hwnd())
	invalidate(a.foot.Hwnd())
}

// untouched tells that the picture is a new one on which nothing was done
// yet, so a picture that is pasted or dropped can take its place.
func (a *App) untouched() bool {
	return a.path == "" && !a.dirty && !a.pic.CanUndo() && len(a.pic.Objects()) == 0
}

// customColors returns the colours that were made in the dialog of
// Windows, as that dialog wants them.
func (a *App) customColors() [16]uint32 {
	var out [16]uint32
	for i := range out {
		out[i] = 0x00FFFFFF
		if i < len(a.cfg.Custom) {
			if c, ok := config.Color(a.cfg.Custom[i]); ok {
				out[i] = colorRef(c.R, c.G, c.B)
			}
		}
	}
	return out
}

// keepCustomColors remembers the colours that were made in the dialog.
func (a *App) keepCustomColors(custom [16]uint32) {
	a.cfg.Custom = a.cfg.Custom[:0]
	for _, c := range custom {
		a.cfg.Custom = append(a.cfg.Custom, config.ColorText(color.RGBA{uint8(c), uint8(c >> 8), uint8(c >> 16), 0xFF}))
	}
	for len(a.cfg.Custom) > 0 && a.cfg.Custom[len(a.cfg.Custom)-1] == "#FFFFFF" {
		a.cfg.Custom = a.cfg.Custom[:len(a.cfg.Custom)-1]
	}
	a.cfg.Custom = slices.Clip(a.cfg.Custom)
}

// viewCorner is the point of the picture at the left top of what the
// window shows of it, where what is pasted goes.
func (a *App) viewCorner() image.Point { return a.view.corner() }
