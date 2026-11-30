package media

import (
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"rsc.io/qr"
)

// maxQRText keeps codes small enough to scan from across a room.
const maxQRText = 300

// QRMark puts a QR code (a link, Wi-Fi, a phone number...) over a corner of a video.
type QRMark struct {
	Text   string `json:"text"`
	Corner string `json:"corner"` // tl | tr | bl | br
	Size   string `json:"size"`   // s | m | l
}

// QR widths as a fraction of the screen's short side: big enough to scan
// from a few metres away.
var qrSizes = map[string]float64{"s": 0.2, "m": 0.28, "l": 0.36}

func checkQRText(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", errors.New("write what the QR code opens")
	}
	if utf8.RuneCountInString(s) > maxQRText {
		return "", errors.New("the QR code text may have up to 300 characters")
	}
	return s, nil
}

// WriteQR draws text as a black-on-white QR code PNG of about px pixels
// square, quiet zone included, with whole pixels per module so it stays sharp.
func WriteQR(text, path string, px int) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := EncodeQR(f, text, px); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// EncodeQR writes the code as WriteQR does, to w.
func EncodeQR(w io.Writer, text string, px int) error {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return err
	}
	const quiet = 4
	modules := code.Size + 2*quiet
	scale := max(1, px/modules)
	side := modules * scale
	img := image.NewGray(image.Rect(0, 0, side, side))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	for y := 0; y < code.Size; y++ {
		for x := 0; x < code.Size; x++ {
			if !code.Black(x, y) {
				continue
			}
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					img.SetGray((x+quiet)*scale+dx, (y+quiet)*scale+dy, color.Gray{})
				}
			}
		}
	}
	return png.Encode(w, img)
}
