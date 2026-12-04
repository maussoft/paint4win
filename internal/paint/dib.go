package paint

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"
)

// A picture on the clipboard of Windows is a "device independent bitmap":
// a header, sometimes a list of colours, and the pixels with blue first,
// the rows filled to a multiple of four bytes and mostly from the bottom
// up.

var errDIB = errors.New("The picture on the clipboard is of a kind that is not known.")

// DIB makes of pixels what the clipboard holds as CF_DIB, with three bytes
// for a pixel.
func DIB(img *image.RGBA) []byte {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	stride := (w*3 + 3) &^ 3
	const header = 40
	out := make([]byte, header+stride*h)
	le := binary.LittleEndian
	le.PutUint32(out[0:], header)
	le.PutUint32(out[4:], uint32(w))
	le.PutUint32(out[8:], uint32(h))
	le.PutUint16(out[12:], 1)  // planes
	le.PutUint16(out[14:], 24) // bits per pixel
	le.PutUint32(out[20:], uint32(stride*h))
	le.PutUint32(out[24:], 3780) // 96 dots per inch, in pixels per metre
	le.PutUint32(out[28:], 3780)
	for y := 0; y < h; y++ {
		src := img.Pix[img.PixOffset(img.Rect.Min.X, img.Rect.Min.Y+y):]
		dst := out[header+(h-1-y)*stride:]
		for x := 0; x < w; x++ {
			dst[x*3], dst[x*3+1], dst[x*3+2] = src[x*4+2], src[x*4+1], src[x*4]
		}
	}
	return out
}

// FromDIB makes pixels of what the clipboard holds as CF_DIB. They have no
// gaps: what a program means with the fourth byte of a pixel differs too
// much to go by.
func FromDIB(data []byte) (*image.RGBA, error) {
	le := binary.LittleEndian
	if len(data) < 40 {
		return nil, errDIB
	}
	head := int(le.Uint32(data))
	if head < 40 || head > len(data) {
		return nil, errDIB
	}
	w, h := int(int32(le.Uint32(data[4:]))), int(int32(le.Uint32(data[8:])))
	down := h < 0 // the rows are from the top down
	if down {
		h = -h
	}
	bits, packing, used := int(le.Uint16(data[14:])), le.Uint32(data[16:]), int(le.Uint32(data[32:]))
	if w <= 0 || h <= 0 || w > 1<<16 || h > 1<<16 {
		return nil, errDIB
	}
	if w*h > MaxPixels {
		return nil, ErrTooLarge
	}
	at := head
	var colors []color.RGBA
	switch {
	case packing == 0 && (bits == 1 || bits == 4 || bits == 8):
		if used <= 0 || used > 1<<bits {
			used = 1 << bits
		}
		if len(data) < at+used*4 {
			return nil, errDIB
		}
		for i := 0; i < used; i++ {
			c := data[at+i*4:]
			colors = append(colors, color.RGBA{c[2], c[1], c[0], 0xFF})
		}
		at += used * 4
	case packing == 0 && (bits == 24 || bits == 32):
	case packing == 3 && bits == 32:
		// Which bits are red, green and blue is told: in a long header, or
		// after a short one. Only the usual order is known here.
		if len(data) < 52 || le.Uint32(data[40:]) != 0xFF0000 || le.Uint32(data[44:]) != 0xFF00 || le.Uint32(data[48:]) != 0xFF {
			return nil, errDIB
		}
		if head == 40 {
			at += 12
		}
	default:
		return nil, errDIB
	}
	stride := (w*bits + 31) / 32 * 4
	if len(data) < at+stride*h {
		return nil, errDIB
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		from := h - 1 - y
		if down {
			from = y
		}
		row := data[at+from*stride:][:stride]
		dst := img.Pix[y*img.Stride:][:w*4]
		for x := 0; x < w; x++ {
			var c color.RGBA
			switch bits {
			case 32:
				c = color.RGBA{row[x*4+2], row[x*4+1], row[x*4], 0xFF}
			case 24:
				c = color.RGBA{row[x*3+2], row[x*3+1], row[x*3], 0xFF}
			default:
				var i int
				switch bits {
				case 8:
					i = int(row[x])
				case 4:
					i = int(row[x/2]>>(4*(1-x%2))) & 0xF
				default:
					i = int(row[x/8]>>(7-x%8)) & 1
				}
				c = color.RGBA{0, 0, 0, 0xFF}
				if i < len(colors) {
					c = colors[i]
				}
			}
			dst[x*4], dst[x*4+1], dst[x*4+2], dst[x*4+3] = c.R, c.G, c.B, 0xFF
		}
	}
	return img, nil
}
