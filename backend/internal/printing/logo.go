package printing

import (
	"bytes"
	_ "embed" // nhúng logo 1-bit
	"image"
	"image/draw"
	"image/png"
	"sync"
)

// Logo Sỹ Mai đã chuyển đen trắng 1-bit (design/brand): 288px cho K80, 192px cho K58.
//
//go:embed assets/logo-k80.png
var logoK80PNG []byte

//go:embed assets/logo-k58.png
var logoK58PNG []byte

var (
	logoOnce         sync.Once
	logoK80, logoK58 image.Image
)

func loadLogos() {
	logoK80, _ = png.Decode(bytes.NewReader(logoK80PNG))
	logoK58, _ = png.Decode(bytes.NewReader(logoK58PNG))
}

// logoFor trả logo phù hợp bề rộng giấy (chấm); nil nếu không giải mã được.
func logoFor(width int) image.Image {
	logoOnce.Do(loadLogos)
	if width >= dotsK80 {
		return logoK80
	}
	return logoK58
}

// logo vẽ logo cửa hàng căn giữa ở đầu hóa đơn.
func (l *layout) logo() {
	im := logoFor(l.w)
	if im == nil {
		return
	}
	b := im.Bounds()
	l.add(b.Dy()+4, func(img *image.Gray, y int) {
		x := (l.w - b.Dx()) / 2
		draw.Draw(img, image.Rect(x, y, x+b.Dx(), y+b.Dy()), im, b.Min, draw.Src)
	})
}
