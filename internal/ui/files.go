//go:build windows

package ui

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/maussoft/paint4win/internal/diag"
	"github.com/maussoft/paint4win/internal/paint"
	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/win"
	"github.com/rodrigocfd/windigo/x/cosh"
	"github.com/rodrigocfd/windigo/x/winsh"
	"golang.org/x/sys/windows"
)

// The kinds of files in the dialog to save, in its order.
var fileTypes = []struct{ format, name, spec, ext string }{
	{paint.FormatPNG, "PNG", "*.png", "png"},
	{paint.FormatJPEG, "JPEG", "*.jpg;*.jpeg", "jpg"},
	{paint.FormatBMP, "Bitmap", "*.bmp", "bmp"},
}

// openExts lists the endings of the files that can be opened.
var openExts = []string{".png", ".jpg", ".jpeg", ".gif", ".bmp", ".tif", ".tiff", ".webp"}

// maxFile is how large a file can be to be opened.
const maxFile = 1 << 30

// writable tells that a picture can be saved in the file that it was
// opened from: the endings of the kinds of files that are written.
func writable(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".bmp":
		return true
	}
	return false
}

// confirmSave asks what to do with a picture that is not saved. It returns
// false when the user cancels, or when saving fails.
func (a *App) confirmSave() bool {
	if !a.dirty {
		return true
	}
	question := "Do you want to save changes to " + a.name() + "?"
	const idSave, idDont = 100, 101
	ret, err := win.TaskDialogIndirect(&win.TASKDIALOGCONFIG{
		HwndParent:      a.wnd.Hwnd(),
		Flags:           co.TDF_ALLOW_DIALOG_CANCELLATION | co.TDF_POSITION_RELATIVE_TO_WINDOW,
		WindowTitle:     appName,
		MainInstruction: question,
		Buttons: []win.TASKDIALOG_BUTTON{
			{Id: idSave, Text: "&Save"},
			{Id: idDont, Text: "Do&n't Save"},
			{Id: co.ID_CANCEL, Text: "Cancel"},
		},
		DefaultButtonId: idSave,
	})
	if err != nil { // no task dialogs: the plain question
		ret, _ = a.wnd.Hwnd().MessageBox(question, appName, co.MB_YESNOCANCEL|co.MB_ICONEXCLAMATION)
		switch ret {
		case co.ID_YES:
			ret = idSave
		case co.ID_NO:
			ret = idDont
		}
	}
	switch ret {
	case idSave:
		return a.save()
	case idDont:
		return true
	}
	return false
}

// newFile starts a new picture, which is white.
func (a *App) newFile() {
	a.view.settle()
	if !a.confirmSave() {
		return
	}
	a.setPicture(paint.Blank(newWidth, newHeight, white, a.typer), "")
}

// openDialog asks for a file and opens it.
func (a *App) openDialog() {
	a.view.settle()
	if !a.confirmSave() {
		return
	}
	current := a.path
	if current == "" && a.cfg.OpenDir != "" {
		current = filepath.Join(a.cfg.OpenDir, untitled)
	}
	if path, ok := openFileDialog(a.wnd.Hwnd(), current, openExts); ok {
		a.open(path)
	}
}

// open makes the picture of a file the picture of the window. A PNG file
// that paint4win saved comes back with its objects.
func (a *App) open(path string) bool {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	logged := diag.File("open", path)
	restore := waitCursor()
	var p *paint.Picture
	data, err := readFile(path)
	if err == nil {
		p, err = paint.Decode(data, a.typer)
	}
	restore()
	logged(err)
	if err != nil {
		a.wnd.Hwnd().MessageBox("Cannot open "+path+".\n\n"+reason(err), appName, co.MB_ICONEXCLAMATION)
		return false
	}
	a.setPicture(p, path)
	a.cfg.OpenDir = filepath.Dir(path)
	a.keepSettings()
	return true
}

// openStdin makes the picture that comes in on the standard input the
// picture of the window. It is a new one: it has no file and is not saved.
func (a *App) openStdin() {
	restore := waitCursor()
	var p *paint.Picture
	data, err := io.ReadAll(io.LimitReader(os.Stdin, maxFile+1))
	if err == nil && len(data) > maxFile {
		err = paint.ErrTooLarge
	}
	if err == nil {
		p, err = paint.Decode(data, a.typer)
	}
	restore()
	if err != nil {
		a.wnd.Hwnd().MessageBox("Cannot open the picture from the standard input.\n\n"+reason(err), appName, co.MB_ICONEXCLAMATION)
		return
	}
	a.setPicture(p, "")
	a.dirty = true
	a.update()
}

// readFile reads a file that is not too large to be a picture.
func readFile(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > maxFile {
		return nil, paint.ErrTooLarge
	}
	return os.ReadFile(path)
}

// save saves the picture in its file, and asks for one when it has none
// that can be written.
func (a *App) save() bool {
	a.view.settle()
	if a.path == "" || !writable(a.path) {
		return a.saveAs()
	}
	return a.write(a.path)
}

// saveAs asks for a file and saves the picture in it.
func (a *App) saveAs() bool {
	a.view.settle()
	name, format := a.path, a.cfg.Format
	switch {
	case name == "":
		name = filepath.Join(a.cfg.SaveDir, untitled)
	case writable(name):
		format = paint.FormatOf(name)
	}
	if len(a.pic.Objects()) > 0 {
		format = paint.FormatPNG // the kind of file that keeps them
	}
	path, ok := saveDialog(a.wnd.Hwnd(), name, format)
	if !ok {
		return false
	}
	return a.write(path)
}

// write saves the picture in a file, in the format that goes with its
// name. The picture goes to a temporary file next to it first, which then
// replaces it. So a file that exists is not lost when writing fails, and
// nothing of a file that was there is left in the new one.
func (a *App) write(path string) bool {
	h := a.wnd.Hwnd()
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	format := paint.FormatOf(path)
	if n := len(a.pic.Objects()); n > 0 && format != paint.FormatPNG {
		// Only a PNG file has room for the objects.
		kind, things := "JPEG", "objects"
		if format == paint.FormatBMP {
			kind = "bitmap"
		}
		if n == 1 {
			things = "object"
		}
		ret, _ := h.MessageBox(fmt.Sprintf("A %s file cannot keep the %d %s of this picture apart: in the file they are a part of the picture, and cannot be changed when it is opened again. A PNG file keeps them.\n\nSave as a %s file anyway?",
			kind, n, things, kind), appName, co.MB_YESNO|co.MB_ICONEXCLAMATION|co.MB_DEFBUTTON2)
		if ret != co.ID_YES {
			return false
		}
	}
	logged := diag.File("save", path)
	restore := waitCursor()
	data, err := a.pic.Encode(format)
	if err == nil {
		tmp := path + ".paint4win.tmp"
		if err = os.WriteFile(tmp, data, 0o644); err == nil {
			err = replaceFile(tmp, path)
		}
		if err != nil {
			os.Remove(tmp)
		}
	}
	restore()
	logged(err)
	if err != nil {
		h.MessageBox("Cannot save "+path+".\n\n"+reason(err), appName, co.MB_ICONEXCLAMATION)
		return false
	}
	a.path, a.dirty = path, false
	a.cfg.SaveDir, a.cfg.Format = filepath.Dir(path), format
	a.keepSettings()
	a.update()
	return true
}

// reason tells why a file could not be read or written, without its name.
func reason(err error) string {
	if pe, ok := err.(*os.PathError); ok {
		return pe.Err.Error()
	}
	if le, ok := err.(*os.LinkError); ok {
		return le.Err.Error()
	}
	text := err.Error()
	if strings.Contains(text, "unknown format") {
		return "This is not a picture that " + appName + " knows."
	}
	return text
}

// replaceFile moves tmp over path.
func replaceFile(tmp, path string) error {
	t, err := windows.UTF16PtrFromString(tmp)
	if err != nil {
		return err
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	if err := windows.MoveFileEx(t, p, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH); err != nil {
		return &os.PathError{Op: "write", Path: path, Err: err}
	}
	return nil
}

// openFileDialog shows the dialog to open a picture, in the folder of
// current. exts are the endings of pictures.
func openFileDialog(owner win.HWND, current string, exts []string) (string, bool) {
	rel := win.NewOleReleaser()
	defer rel.Release()
	var dlg *winsh.IFileOpenDialog
	if err := win.CoCreateInstance(rel, &cosh.CLSID_FileOpenDialog, nil, co.CLSCTX_INPROC_SERVER, &dlg); err != nil {
		return "", false
	}
	opts, _ := dlg.GetOptions()
	dlg.SetOptions(opts | cosh.FOS_FORCEFILESYSTEM | cosh.FOS_FILEMUSTEXIST)
	dlg.SetFileTypes([]winsh.COMDLG_FILTERSPEC{
		{Name: "Pictures", Spec: "*" + strings.Join(exts, ";*")},
		{Name: "All Files (*.*)", Spec: "*.*"},
	})
	if current != "" {
		var folder *winsh.IShellItem
		if winsh.SHCreateItemFromParsingName(rel, filepath.Dir(current), &folder) == nil {
			dlg.SetFolder(folder)
		}
	}
	if ok, _ := dlg.Show(owner); !ok {
		return "", false
	}
	item, err := dlg.GetResult(rel)
	if err != nil {
		return "", false
	}
	path, err := item.GetDisplayName(cosh.SIGDN_FILESYSPATH)
	return path, err == nil && path != ""
}

// saveDialog shows the dialog to save a picture, with the name and the
// folder of current and the kind of file of a format.
func saveDialog(owner win.HWND, current, format string) (string, bool) {
	rel := win.NewOleReleaser()
	defer rel.Release()
	var dlg *winsh.IFileSaveDialog
	if err := win.CoCreateInstance(rel, &cosh.CLSID_FileSaveDialog, nil, co.CLSCTX_INPROC_SERVER, &dlg); err != nil {
		return "", false
	}
	opts, _ := dlg.GetOptions()
	dlg.SetOptions(opts | cosh.FOS_FORCEFILESYSTEM | cosh.FOS_OVERWRITEPROMPT)
	var specs []winsh.COMDLG_FILTERSPEC
	index := 1
	for i, t := range fileTypes {
		specs = append(specs, winsh.COMDLG_FILTERSPEC{Name: t.name + " (" + t.spec + ")", Spec: t.spec})
		if t.format == format {
			index = i + 1
		}
	}
	dlg.SetFileTypes(specs)
	dlg.SetFileTypeIndex(index)
	// The dialog adds the ending of the kind of file that is chosen.
	dlg.SetDefaultExtension(fileTypes[index-1].ext)
	dlg.SetFileName(filepath.Base(strings.TrimSuffix(current, filepath.Ext(current))))
	if dir := filepath.Dir(current); dir != "." && dir != "" {
		var folder *winsh.IShellItem
		if winsh.SHCreateItemFromParsingName(rel, dir, &folder) == nil {
			dlg.SetFolder(folder)
		}
	}
	if ok, _ := dlg.Show(owner); !ok {
		return "", false
	}
	item, err := dlg.GetResult(rel)
	if err != nil {
		return "", false
	}
	path, err := item.GetDisplayName(cosh.SIGDN_FILESYSPATH)
	return path, err == nil && path != ""
}
