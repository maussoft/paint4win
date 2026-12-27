# paint4win

The classic Paint, with text and shapes you can still change after saving.
Every shape, arrow, text and pasted picture stays an object: click it a week
later and move it, give it another colour or change its words. The file is
still an ordinary PNG that every viewer, browser and chat app shows. Written
in Go with [Windigo](https://github.com/rodrigocfd/windigo), as a sibling of
[snip4win](https://github.com/maussoft/snip4win).

![paint4win](screenshot1.png)

It is made to mark up a screenshot: snip it, put arrows, numbered steps and a
callout on it, hide what is not for others to see and save it. The next day
a step number is wrong, so you open the PNG and fix it. There are no layers
to think about and no file format to choose.

There are no filters, no AI fill, no brushes with dozens of settings and no
layers panel. There is no account either, and nothing is sent anywhere. The
only network access is the update check that you start yourself.

## Features

- Lines, arrows, rectangles, ellipses, texts, callouts, numbered steps,
  highlights and pasted pictures are objects. They can be moved, made larger
  or smaller, given another colour, laid in front or behind and taken off, in
  this session or after the file was saved and opened again.
- The pencil, the brush, the eraser and the fill are paint, as in the classic
  Paint: pixels, and nothing to click on afterwards.
- A pencil for thin, sharp lines and a round brush with a smooth edge. Each
  remembers its own size, and so does the eraser.
- A picture is saved as a normal PNG file. The objects are in a part of that
  file that other programs skip. See "The PNG file".
- Arrows with a head that fits the width of their line.
- Steps that count for themselves: every click is the next number, and when
  a step is taken off the ones after it move up.
- Highlights in yellow, green, blue, pink or orange that leave dark text
  dark, as a marker on paper does.
- Callouts: a text in a balloon with a point to what it is about.
- Hide makes a part of the picture unreadable: pixelated, blurred or black.
  The pixels that were there are gone from the file. See "Hide".
- Texts are typed on the picture, where they are, in any font of Windows.
- Colour 1 and colour 2, as in the classic Paint: the left mouse button
  draws with the one and the right button with the other.
- A part of the picture can be marked, moved, copied, cut out and cropped
  to.
- Resize, Canvas Size, Crop, rotate and flip, with the objects.
- Copy and paste of objects, of pictures from other programs and of text.
- Copy Picture, to paste all of the picture in a mail or a chat at once.
- Zoom from 25% to 800%, with Ctrl and the mouse wheel.
- Undo and redo of everything.
- Opens PNG, JPEG, GIF, BMP, TIFF and WebP files, saves PNG, JPEG and BMP.
- Follows the light and dark app mode of Windows.
- Checks for a newer release on request (Help, Check for Updates) and installs
  it, or opens the download page in a portable copy. Nothing is checked
  automatically.

## Objects and paint

What you make with the tools from Line to Highlight is an object. What you
make with the pencil, the brush, the eraser, the fill and Hide is paint: it
changes the pixels of the picture. The objects lie on the paint.

The Select tool works on objects. A click selects one, and then:

- Drag it to move it. The arrow keys move it by a pixel, and by ten with
  Shift. Hold Ctrl while you drag to move a copy.
- Drag one of its handles to change its size, or the end of a line, an arrow
  or the point of a callout. Shift keeps the shape of a box and turns a line
  in steps of 45 degrees.
- Click a colour to give it that colour: the left button for its line or its
  text, the right button for what is inside it. Size in the toolbar changes
  the width of its line and Tools, Font the font of its text.
- Double-click a text or a callout, or press Enter, to change its words. A
  double click on a step asks for its number.
- Delete takes it off. Edit has Bring to Front and Send to Back, and Merge
  into Picture, which makes it paint.

The same tools are under the right mouse button on an object.

Painting over an object makes it paint. A stroke of the brush that crosses
an arrow lands on top of it, so the arrow becomes pixels first, and the same
goes for the eraser, for Hide and for a part of the picture that is cut out.
The picture always is what it shows. Undo brings the object back.

Rotate and Flip in the Image menu turn the objects with the picture. A text
and a callout become paint then, as their letters do not turn.

To mark a part of the picture, drag a box with the Select tool where there
is no object. Drag what is marked to move it, with Ctrl to move a copy.
Delete clears it to colour 2, Ctrl+C copies it and Image, Crop keeps only
that part. With nothing marked, Crop keeps the box of the object that is
selected. A part that is moved is an object as well, like a picture that is
pasted.

## The tools

Every tool has a letter. The letters work when no text is being typed.

| Tool        | Key | What it does                                                                |
| ----------- | --- | --------------------------------------------------------------------------- |
| Select      | S   | Moves and changes an object, or marks a part of the picture                 |
| Pencil      | P   | Paints a thin line of sharp pixels, 1 pixel wide to start with              |
| Brush       | B   | Paints a thick, round line with a smooth edge, 8 pixels to start with       |
| Eraser      | E   | Paints with colour 2                                                        |
| Fill        | F   | Colours an object, or a part of the picture that has one colour             |
| Pick Color  | I   | Takes a colour from the picture, and goes back to the tool that was on      |
| Line        | L   | A straight line                                                             |
| Arrow       | A   | A line that points at something                                             |
| Rectangle   | R   | A box                                                                       |
| Ellipse     | O   | An oval or a circle                                                         |
| Text        | T   | Click and type. Enter starts a new line, a click next to the text ends it   |
| Callout     | C   | Drag from what it is about to where the text goes, and type                 |
| Step Number | N   | A click is the next number in a circle                                      |
| Highlight   | H   | Drag a box over what is to stand out                                        |
| Hide        | D   | Drag a box over what is not for others to see                               |

- Size in the toolbar is the width of a line, from 1 to 32 pixels. `[` and
  `]` make it thinner and wider. The pencil, the brush and the eraser each
  have a size of their own, and the other tools share one.
- Filled Shapes, the last button of the toolbar, fills a new rectangle or
  ellipse with colour 2. With a shape selected the button shows whether that
  shape is filled, and a click on it changes the shape.
- Shift keeps the line of the pencil, the brush and the eraser level, turns
  a line or an arrow in steps of 45 degrees and makes a rectangle a square
  and an ellipse a circle.
- The right mouse button draws with the colours the other way around: the
  line in colour 2 and the inside in colour 1. Under the Select, Text,
  Callout, Step Number, Highlight and Hide tools it opens a menu instead.
- Esc gives up what is being drawn, and the other mouse button does so too.
- A new step can be put in its place before the mouse button comes up.
- The colours are at the bottom: colour 1 over colour 2, and twenty colours
  to click. The left button chooses colour 1 and the right button colour 2.
  A click on one of the two boxes, or on the palette next to the colours,
  opens the colour dialog of Windows for any other colour. `X` swaps the
  two.
- The bar at the bottom tells where the mouse is on the picture, how large
  what is selected is, the size of the picture and the zoom.
- The three handles at the right and at the bottom of the picture give it
  another size: more room in colour 2, or less picture.

## The PNG file

A picture is saved as a PNG file of the picture as it shows, with the
objects drawn on it. Any program opens it, and nothing has to be exported.

PNG lets a file have parts ("chunks") that a program does not know and
skips. paint4win adds one, with the name `paNT`. It holds the objects, and
the pixels that are under them, so an object can be moved away and the
picture behind it is there. When paint4win opens the file, everything is an
object again.

Things to know:

- The file is a little larger than without the objects: by the pixels that
  the objects cover, compressed.
- A program that changes the picture and saves it leaves the chunk out, as
  the PNG standard asks. The file is then just a picture. When a program
  keeps the chunk anyway, paint4win sees that the pixels are not the ones it
  saved and opens the file as the picture that it shows.
- Websites and chat apps often make a new file of a picture that is sent.
  The picture arrives, the objects do not. That is also the way to give
  somebody the picture without them: Image, Merge All Objects into Picture
  before saving does the same.
- JPEG and BMP files have no room for the objects. paint4win asks before it
  saves a picture with objects as one of those.
- What Undo can take back is not in the file. A file holds the picture as
  it is, not how it came to be.

## Hide

Hide is for a password, a name or an amount that is on a screenshot. Drag a
box over it. The arrow next to the button chooses what the box does:
Pixelate, Blur or Black Out.

Hide changes the pixels. It is paint, not an object, so there is nothing
under it that the file could keep: the pixels that were there are in no part
of the file, also not in the chunk with the objects. An object that lies in
the box becomes paint first and is hidden with the rest.

This is not so for an object that covers something. A black rectangle over
a password is an object, and the file keeps the pixels under it so that the
rectangle can be moved: whoever opens the file in paint4win moves it away
and reads the password. To hide something, use Hide. Or merge the rectangle
into the picture (Edit, Merge into Picture) before saving.

Pixelate and Blur make text unreadable to the eye. Of a few large letters or
digits something can sometimes be guessed back from the blocks. Black Out
leaves nothing to guess.

Hide can be taken back with Undo until the window is closed. A file is
written new and whole and then takes the place of a file with the same name,
so nothing of an older picture is left at the end of it.

## Keyboard and mouse

| Key                           | Action                                         |
| ----------------------------- | ---------------------------------------------- |
| Ctrl+N                        | New picture                                    |
| Ctrl+O                        | Open                                           |
| Ctrl+S                        | Save                                           |
| Ctrl+Shift+S                  | Save As                                        |
| Ctrl+Z                        | Undo                                           |
| Ctrl+Y, Ctrl+Shift+Z          | Redo                                           |
| Ctrl+X, Ctrl+C, Ctrl+V        | Cut, copy and paste                            |
| Ctrl+Shift+C                  | Copy all of the picture, whatever is selected  |
| Ctrl+A                        | Mark all of the picture                        |
| Ctrl+Shift+X                  | Crop to what is marked                         |
| Delete                        | Take off the object, or clear what is marked   |
| Enter, F2                     | Type in the text that is selected              |
| Arrow keys                    | Move the object by a pixel, with Shift by ten  |
| Esc                           | Give up what is being drawn, or end the typing |
| S P B E F I L A R O T C N H D | The tools                                      |
| [ and ]                       | A thinner and a wider line                     |
| X                             | Swap colour 1 and colour 2                     |
| Ctrl+Plus, Ctrl+Minus         | Zoom in and out                                |
| Ctrl+0                        | Actual size                                    |
| Ctrl+wheel                    | Zoom in and out around the mouse               |
| Wheel, Shift+wheel            | Scroll up and down, left and right             |
| Ctrl+W                        | Close the window                               |
| F1                            | Help                                           |

A picture file that is dropped on the window is opened.

Copy puts an object on the clipboard as the object, for paint4win, and as a
picture, for every other program. With a part marked it copies that part, and
with nothing selected all of the picture. What was just drawn is still
selected, so use Copy Picture (Ctrl+Shift+C) to copy all of the picture
whatever is selected. Every program gets it as it shows, without the objects
and the pixels under them.

Paste takes an object of paint4win, a
picture or a text. A picture that is pasted into a new, empty picture
becomes the picture. Into another one it is an object, and the picture grows
when it does not fit.

## Command line

    paint4win [file]
    paint4win -
    paint4win --demo

`-` reads the picture from the standard input and opens it as a new picture
without a file, for example `type shot.png | paint4win -` in a command prompt.
[snip4win](https://github.com/maussoft/snip4win) starts paint4win this way
to edit a snip.

`--demo` is for screenshots of paint4win itself: it opens with a picture
that is made up, of a program that does not exist, and with the settings of
a first run. The saved settings are not read and not changed, so it is safe
to use next to a real install.

## Install

Download `paint4win-<version>-amd64.msi` from the
[releases](https://github.com/maussoft/paint4win/releases) and run it. It
installs `paint4win.exe` in `%LOCALAPPDATA%\Programs\paint4win` and adds a
"paint4win" shortcut to the Start menu. It installs for the current user
only, so it does not need admin rights. Newer versions replace older ones.
The installer is signed by Maussoft B.V., see "Code signing" below.

After the install paint4win is in the "Open with" list of Explorer for
pictures and `paint4win` works in the Run box. It does not take over any
kind of file: choose "Open with", "Choose another app" and "Always" if you
want that.

To use it without installing, download `paint4win-<version>-amd64.exe`
instead and run it from anywhere. It is the same program the installer
installs. The settings still go to `%APPDATA%\paint4win`, and Check for
Updates opens the download page instead of installing. For Windows on ARM
there is `paint4win-<version>-arm64.exe`, a native build that is only
available as a portable exe; the installer works there too, but runs the
amd64 build emulated.

Each release has a `SHA256SUMS` file. To check a download, compare its hash
with the one listed there, for example in PowerShell:

    Get-FileHash paint4win-<version>-amd64.exe

### Code signing

The installer and the exes are signed with a Certum code signing certificate
issued to Maussoft B.V. To check, right-click the file in Explorer, choose
Properties and open the "Digital Signatures" tab. SmartScreen may still warn
about a new release until enough people have downloaded it ("More info", "Run
anyway"). Do not run a file that is not signed by Maussoft B.V. The source and
the build script are in this repository, so you can also build the exe
yourself.

It runs on 64-bit Windows 10 and 11.

## Data

Settings (the colours, the sizes of the tools, the font, the highlight, the way
to hide, the window position and the folder and the format of the last file)
are in `%APPDATA%\paint4win\settings.json`. A picture is kept in memory;
nothing of it is written to disk before you save it. The only network access
is the update check you start yourself.

paint4win keeps no log. When you record a problem in bugs4win, paint4win sends to
it what you do and what it does, with pictures of its windows, until you stop the
recording. What you type in password boxes is left out.

## Build (on Linux)

Install the tools once:

    sudo apt install jq wixl msitools wine
    go install github.com/tc-hib/go-winres@latest

The icon, manifest (visual styles, DPI awareness) and version info are compiled
from `winres/` into `cmd/paint4win/rsrc_windows_<arch>.syso`, which is not
committed. `run.sh` and `release.sh` generate it.

    go test ./...
    ./run.sh [file]

`run.sh` builds `paint4win.exe` and runs it with Wine. Wine has its own
`%APPDATA%`, so the settings there are kept apart from a real install.
`PAINT4WIN_THEME=dark ./run.sh` shows the dark colours. Wine draws the menu
bar itself, always white, and has no dark menus and scrollbars. `./run.sh
--demo` opens with a made-up picture, see "Command line".

`./screenshot.sh` makes the picture in this readme, with `--demo`
in Wine and the title bar of Windows 11 drawn around it.

The icon is `winres/icon.svg`. After changing it, run `go run ./tools/genicon`
(needs Inkscape) to render the PNG files next to it. The icons of the toolbar
are [Fluent UI System Icons](https://github.com/microsoft/fluentui-system-icons)
(MIT), in `internal/icons/svg`.

## Release

    ./release.sh          # 0.1.0 -> 0.1.1 (build, the default)
    ./release.sh minor    # 0.1.1 -> 0.2.0
    ./release.sh major    # 0.2.0 -> 1.0.0
    ./release.sh msi      # only build the MSI of the current version

`release.sh` needs a clean working tree. It raises the version in
`winres/winres.json` (`file_version`, as `major.minor.build.revision`; the
revision goes up on every release), runs the tests, builds
`dist/paint4win-<version>-amd64.msi`, the portable
`dist/paint4win-<version>-amd64.exe` and `dist/paint4win-<version>-arm64.exe`
and `dist/SHA256SUMS`, commits and pushes the version bump and creates the
GitHub release with those four files. wixl cannot build an arm64 MSI, so arm64
is only a portable exe. Besides the build tools above it needs the GitHub CLI
(`gh`). The installer is defined in `installer/paint4win.wxs`. `release.sh`
signs the exes and the MSI with
[ssctl](https://github.com/mevdschee/simplysign-go) and the Certum certificate
in SimplySign; run `ssctl login` first and log in with a token from the
SimplySign mobile app. SimplySign Desktop is not needed.

## Layout

- `internal/paint`: the picture. The pixels, the objects on them and undo
  and redo (`paint.go`), what an object is and how it is moved and reshaped
  (`object.go`), how objects become pixels (`render.go`), the pencil, the
  brush, the fill and Hide (`brush.go`), the PNG file with its chunk, JPEG
  and BMP (`file.go`) and the bitmap of the clipboard (`dib.go`). No user
  interface, tested on any platform.
- `internal/ui`: the window. `app.go` the window, its menu and its commands,
  `toolbar.go` the toolbar, `colorbar.go` the colours and the status at the
  bottom, `canvas.go` the picture and what the mouse and the keys do on it,
  `typing.go` typing a text on the picture, `text.go` the letters of
  Windows as pixels, `files.go` opening and saving, `clipboard.go` copying
  and pasting, `dialogs.go` the dialogs, `theme.go` light and dark,
  `draw.go` pictures and icons, `demo.go` the made-up picture of `--demo`.
- `internal/icons`: the icons of the toolbar, drawn from SVG at the size that
  the screen asks for.
- `internal/config`, `internal/update`: settings and the update check.

## License

MIT, see [LICENSE](LICENSE).
