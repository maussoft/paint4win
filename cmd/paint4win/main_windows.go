// Command paint4win is the classic Paint, with text and shapes that can
// still be changed after saving: they are kept in the PNG file, which
// stays a picture that every program opens.
package main

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/maussoft/paint4win/internal/diag"
	"github.com/maussoft/paint4win/internal/ui"
	"github.com/maussoft/paint4win/internal/update"
	"github.com/rodrigocfd/windigo/co"
	wui "github.com/rodrigocfd/windigo/ui"
	"github.com/rodrigocfd/windigo/win"
)

// version is set at build time by release.sh (-ldflags -X main.version=...).
var version = "dev"

func main() {
	runtime.LockOSThread() // the Win32 GUI is single-threaded
	diag.Start("paint4win", version, update.Verify)

	defer func() {
		if r := recover(); r != nil {
			diag.Crash(r, debug.Stack())
			wui.MsgError(nil, "paint4win", "paint4win crashed", fmt.Sprintf("%v\n\n%s", r, debug.Stack()))
			os.Exit(2)
		}
	}()

	// COM is needed for the file dialogs.
	win.CoInitializeEx(co.COINIT_APARTMENTTHREADED | co.COINIT_DISABLE_OLE1DDE)
	defer win.CoUninitialize()

	diag.Exit(ui.Run(version, parseArgs(os.Args[1:])))
}

// parseArgs reads the command line: the picture to open. "-" reads
// the picture from the standard input, which is how snip4win hands over a
// snip. "--demo" opens with a picture that is made up, for screenshots of
// paint4win itself.
func parseArgs(args []string) (opts ui.Options) {
	for _, arg := range args {
		switch strings.ToLower(arg) {
		case "--demo", "/demo":
			opts.Demo = true
		case "-":
			opts.Stdin = true
		default:
			if opts.Path == "" && arg != "" {
				opts.Path = arg
			}
		}
	}
	return opts
}
