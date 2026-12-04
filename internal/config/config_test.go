package config

import (
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSaveAndLoad(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sub")
	if got := Load(dir); !reflect.DeepEqual(got, Default()) {
		t.Fatalf("without a file: %+v", got)
	}
	s := Default()
	s.Color1, s.Color2, s.Width, s.Pencil, s.Brush, s.Eraser, s.Filled = "#ED1C24", "#FFF200", 8, 2, 20, 32, true
	s.Highlight, s.Hide = HighlightPink, HideBlur
	s.Font, s.FontSize, s.Bold, s.Italic = "Arial", 32, true, true
	s.Custom = []string{"#123456", "#abcdef"}
	s.OpenDir, s.SaveDir, s.Format = `C:\Users\me\Pictures`, `D:\out`, "jpeg"
	s.X, s.Y, s.W, s.H, s.Maximized = 40, -30, 900, 700, true
	if err := s.Save(dir); err != nil {
		t.Fatal(err)
	}
	if got := Load(dir); !reflect.DeepEqual(got, s) {
		t.Fatalf("got %+v, want %+v", got, s)
	}
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte("{broken"), 0o600)
	if got := Load(dir); !reflect.DeepEqual(got, Default()) {
		t.Fatalf("with a broken file: %+v", got)
	}
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"width":5}`), 0o600)
	if got := Load(dir); got.Width != 5 || got.Pencil != 1 || got.Brush != 8 || got.Color1 != "#000000" || got.Font != "Segoe UI" {
		t.Fatalf("with a partial file: %+v", got)
	}
	// Values that make no sense give way to the defaults.
	os.WriteFile(filepath.Join(dir, "settings.json"),
		[]byte(`{"color1":"red","color2":"#12","width":4,"eraser":0,"highlight":"mud","hide":"paint","font":"","fontSize":2,"custom":["#00FF00","x"],"format":"gif"}`), 0o600)
	got, d := Load(dir), Default()
	if len(got.Custom) != 1 || got.Custom[0] != "#00FF00" {
		t.Fatalf("the colours that were made: %v", got.Custom)
	}
	got.Custom = nil
	if !reflect.DeepEqual(got, d) {
		t.Fatalf("with a strange file: %+v", got)
	}
}

func TestColors(t *testing.T) {
	c, ok := Color("#0080FF")
	if !ok || c != (color.RGBA{0x00, 0x80, 0xFF, 0xFF}) {
		t.Errorf("#0080FF is %v", c)
	}
	if ColorText(c) != "#0080FF" {
		t.Errorf("the text of it is %s", ColorText(c))
	}
	for _, s := range []string{"", "0080FF", "#0080F", "#0080FG", "#0080FF00"} {
		if _, ok := Color(s); ok {
			t.Errorf("%q is a colour", s)
		}
	}
	d := Default()
	if _, ok := Color(d.Color1); !ok {
		t.Errorf("the default colour is not one: %+v", d)
	}
}
