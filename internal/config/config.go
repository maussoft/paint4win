// Package config keeps the settings of paint4win in
// %APPDATA%\paint4win\settings.json.
package config

import (
	"encoding/hex"
	"encoding/json"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Widths lists the widths of a line, in pixels, in the order of the Size
// menu.
var Widths = []int{1, 2, 3, 5, 8, 12, 20, 32}

// The colours of a highlight.
const (
	HighlightYellow = "yellow"
	HighlightGreen  = "green"
	HighlightBlue   = "blue"
	HighlightPink   = "pink"
	HighlightOrange = "orange"
)

// Highlights lists the colours of a highlight, in the order of its menu.
var Highlights = []string{HighlightYellow, HighlightGreen, HighlightBlue, HighlightPink, HighlightOrange}

// The ways to hide what is in a rectangle.
const (
	HidePixelate = "pixelate"
	HideBlur     = "blur"
	HideBlackOut = "blackout"
)

// Hides lists the ways to hide, in the order of the menu.
var Hides = []string{HidePixelate, HideBlur, HideBlackOut}

// Settings is everything that is remembered between runs.
type Settings struct {
	Color1 string `json:"color1"` // of lines and text, as #RRGGBB
	Color2 string `json:"color2"` // of what is inside a shape, and of the eraser

	Width  int  `json:"width"`  // of the line of the shapes
	Pencil int  `json:"pencil"` // the width of the pencil
	Brush  int  `json:"brush"`  // the width of the brush
	Eraser int  `json:"eraser"` // the width of the eraser
	Filled bool `json:"filled"` // a shape gets an inside

	Highlight string `json:"highlight"` // the colour of a highlight
	Hide      string `json:"hide"`      // the way to hide

	// The font of a text.
	Font     string `json:"font"`
	FontSize int    `json:"fontSize"` // in pixels of the picture
	Bold     bool   `json:"bold"`
	Italic   bool   `json:"italic"`

	// The colours that were made in the dialog of Windows, as #RRGGBB.
	Custom []string `json:"custom,omitempty"`

	OpenDir string `json:"openDir"` // the folder of the file that was opened last
	SaveDir string `json:"saveDir"` // the folder of the file that was saved last
	Format  string `json:"format"`  // its format: "png", "jpeg" or "bmp"

	// The window, in pixels; a width of 0 lets Windows choose.
	X         int  `json:"x"`
	Y         int  `json:"y"`
	W         int  `json:"w"`
	H         int  `json:"h"`
	Maximized bool `json:"maximized"`
}

// Default returns the settings of a first run.
func Default() *Settings {
	return &Settings{
		Color1: "#000000", Color2: "#FFFFFF", Width: 3, Pencil: 1, Brush: 8, Eraser: 12,
		Highlight: HighlightYellow, Hide: HidePixelate,
		Font: "Segoe UI", FontSize: 20, Format: "png",
	}
}

// Color returns the colour of a text like #RRGGBB, and whether it is one.
func Color(s string) (color.RGBA, bool) {
	if len(s) != 7 || s[0] != '#' {
		return color.RGBA{}, false
	}
	b, err := hex.DecodeString(s[1:])
	if err != nil {
		return color.RGBA{}, false
	}
	return color.RGBA{b[0], b[1], b[2], 0xFF}, true
}

// ColorText returns a colour as a text like #RRGGBB.
func ColorText(c color.RGBA) string {
	return "#" + strings.ToUpper(hex.EncodeToString([]byte{c.R, c.G, c.B}))
}

// Dir returns the folder of the settings file.
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "paint4win"), nil
}

// Load reads the settings; without a readable file it returns the defaults.
func Load(dir string) *Settings {
	s := Default()
	data, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil {
		return s
	}
	if json.Unmarshal(data, s) != nil {
		return Default()
	}
	s.Check()
	return s
}

// Check replaces values that make no sense by the defaults.
func (s *Settings) Check() {
	d := Default()
	if _, ok := Color(s.Color1); !ok {
		s.Color1 = d.Color1
	}
	if _, ok := Color(s.Color2); !ok {
		s.Color2 = d.Color2
	}
	if !slices.Contains(Widths, s.Width) {
		s.Width = d.Width
	}
	if !slices.Contains(Widths, s.Pencil) {
		s.Pencil = d.Pencil
	}
	if !slices.Contains(Widths, s.Brush) {
		s.Brush = d.Brush
	}
	if !slices.Contains(Widths, s.Eraser) {
		s.Eraser = d.Eraser
	}
	if !slices.Contains(Highlights, s.Highlight) {
		s.Highlight = d.Highlight
	}
	if !slices.Contains(Hides, s.Hide) {
		s.Hide = d.Hide
	}
	if s.Font == "" || len(s.Font) > 31 {
		s.Font = d.Font
	}
	if s.FontSize < 6 || s.FontSize > 400 {
		s.FontSize = d.FontSize
	}
	s.Custom = slices.DeleteFunc(s.Custom, func(c string) bool {
		_, ok := Color(c)
		return !ok
	})
	if len(s.Custom) > 16 {
		s.Custom = s.Custom[:16]
	}
	if s.Format != "png" && s.Format != "jpeg" && s.Format != "bmp" {
		s.Format = d.Format
	}
}

// Save writes the settings.
func (s *Settings) Save(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, "settings.json.tmp")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, "settings.json"))
}
