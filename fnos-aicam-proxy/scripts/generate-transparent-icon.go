package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

const scale = 4

type point struct {
	x float64
	y float64
}

func main() {
	root := filepath.Join("packaging", "fnos", "fnos-aicam-proxy")
	must(writeIcon(filepath.Join(root, "ICON.PNG"), 64))
	must(writeIcon(filepath.Join(root, "ICON_256.PNG"), 256))

	ui := filepath.Join(root, "app", "ui", "images")
	for _, name := range []string{"icon_64.png", "icon-64.png", "aicamproxy-icon-64.png", "aicamproxy-icon-v2_64.png"} {
		must(writeIcon(filepath.Join(ui, name), 64))
	}
	for _, name := range []string{"icon_256.png", "icon-256.png", "aicamproxy-icon-256.png", "aicamproxy-icon-v2_256.png"} {
		must(writeIcon(filepath.Join(ui, name), 256))
	}
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func writeIcon(path string, size int) error {
	hi := size * scale
	canvas := image.NewRGBA(image.Rect(0, 0, hi, hi))
	drawIcon(canvas, float64(hi))

	out := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var r, g, b, a uint32
			for sy := 0; sy < scale; sy++ {
				for sx := 0; sx < scale; sx++ {
					cr, cg, cb, ca := canvas.At(x*scale+sx, y*scale+sy).RGBA()
					r += cr
					g += cg
					b += cb
					a += ca
				}
			}
			div := uint32(scale * scale)
			out.SetRGBA(x, y, color.RGBA{
				R: uint8((r / div) >> 8),
				G: uint8((g / div) >> 8),
				B: uint8((b / div) >> 8),
				A: uint8((a / div) >> 8),
			})
		}
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return png.Encode(file, out)
}

func drawIcon(img *image.RGBA, size float64) {
	c := point{size * 0.5, size * 0.5}
	drawCircle(img, c, size*0.46, rgba(2, 18, 30, 250))
	drawCircle(img, c, size*0.405, rgba(8, 42, 60, 255))
	drawRing(img, c, size*0.35, size*0.047, rgba(16, 202, 222, 255))
	drawRing(img, c, size*0.245, size*0.024, rgba(52, 238, 246, 240))

	bladeA := rgba(21, 196, 224, 245)
	bladeB := rgba(8, 118, 166, 245)
	for i := 0; i < 6; i++ {
		a0 := -math.Pi/2 + float64(i)*math.Pi/3
		a1 := a0 + math.Pi/3
		col := bladeA
		if i%2 == 1 {
			col = bladeB
		}
		drawPoly(img, []point{
			c,
			{c.x + math.Cos(a0)*size*0.205, c.y + math.Sin(a0)*size*0.205},
			{c.x + math.Cos((a0+a1)/2)*size*0.125, c.y + math.Sin((a0+a1)/2)*size*0.125},
			{c.x + math.Cos(a1)*size*0.205, c.y + math.Sin(a1)*size*0.205},
		}, col)
	}
	drawCircle(img, c, size*0.105, rgba(5, 27, 39, 255))
	drawCircle(img, point{size * 0.465, size * 0.46}, size*0.026, rgba(110, 255, 255, 210))

	drawLine(img, point{size * 0.13, size * 0.56}, point{size * 0.39, size * 0.56}, size*0.035, rgba(41, 231, 244, 255))
	drawPoly(img, []point{
		{size * 0.13, size * 0.56},
		{size * 0.235, size * 0.49},
		{size * 0.235, size * 0.63},
	}, rgba(41, 231, 244, 255))
	drawLine(img, point{size * 0.61, size * 0.56}, point{size * 0.87, size * 0.56}, size*0.035, rgba(255, 174, 28, 255))
	drawPoly(img, []point{
		{size * 0.87, size * 0.56},
		{size * 0.765, size * 0.49},
		{size * 0.765, size * 0.63},
	}, rgba(255, 174, 28, 255))

	for _, x := range []float64{0.3, 0.7} {
		drawLine(img, point{size * x, size * 0.68}, point{size * x, size * 0.74}, size*0.018, rgba(41, 231, 244, 220))
		drawCircle(img, point{size * x, size * 0.765}, size*0.026, rgba(41, 231, 244, 235))
	}
}

func rgba(r, g, b, a uint8) color.RGBA {
	return color.RGBA{R: r, G: g, B: b, A: a}
}

func drawCircle(img *image.RGBA, c point, r float64, col color.RGBA) {
	minX := int(math.Max(0, math.Floor(c.x-r-1)))
	maxX := int(math.Min(float64(img.Bounds().Dx()-1), math.Ceil(c.x+r+1)))
	minY := int(math.Max(0, math.Floor(c.y-r-1)))
	maxY := int(math.Min(float64(img.Bounds().Dy()-1), math.Ceil(c.y+r+1)))
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			if math.Hypot(float64(x)+0.5-c.x, float64(y)+0.5-c.y) <= r {
				blend(img, x, y, col)
			}
		}
	}
}

func drawRing(img *image.RGBA, c point, r, width float64, col color.RGBA) {
	outer := r + width/2
	inner := r - width/2
	minX := int(math.Max(0, math.Floor(c.x-outer-1)))
	maxX := int(math.Min(float64(img.Bounds().Dx()-1), math.Ceil(c.x+outer+1)))
	minY := int(math.Max(0, math.Floor(c.y-outer-1)))
	maxY := int(math.Min(float64(img.Bounds().Dy()-1), math.Ceil(c.y+outer+1)))
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			d := math.Hypot(float64(x)+0.5-c.x, float64(y)+0.5-c.y)
			if d >= inner && d <= outer {
				blend(img, x, y, col)
			}
		}
	}
}

func drawLine(img *image.RGBA, a, b point, width float64, col color.RGBA) {
	minX := int(math.Max(0, math.Floor(math.Min(a.x, b.x)-width)))
	maxX := int(math.Min(float64(img.Bounds().Dx()-1), math.Ceil(math.Max(a.x, b.x)+width)))
	minY := int(math.Max(0, math.Floor(math.Min(a.y, b.y)-width)))
	maxY := int(math.Min(float64(img.Bounds().Dy()-1), math.Ceil(math.Max(a.y, b.y)+width)))
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			if distanceToSegment(point{float64(x) + 0.5, float64(y) + 0.5}, a, b) <= width/2 {
				blend(img, x, y, col)
			}
		}
	}
}

func drawPoly(img *image.RGBA, pts []point, col color.RGBA) {
	minX, maxX := pts[0].x, pts[0].x
	minY, maxY := pts[0].y, pts[0].y
	for _, p := range pts[1:] {
		minX = math.Min(minX, p.x)
		maxX = math.Max(maxX, p.x)
		minY = math.Min(minY, p.y)
		maxY = math.Max(maxY, p.y)
	}
	for y := int(math.Max(0, math.Floor(minY))); y <= int(math.Min(float64(img.Bounds().Dy()-1), math.Ceil(maxY))); y++ {
		for x := int(math.Max(0, math.Floor(minX))); x <= int(math.Min(float64(img.Bounds().Dx()-1), math.Ceil(maxX))); x++ {
			if insidePoly(point{float64(x) + 0.5, float64(y) + 0.5}, pts) {
				blend(img, x, y, col)
			}
		}
	}
}

func insidePoly(p point, pts []point) bool {
	inside := false
	j := len(pts) - 1
	for i := range pts {
		if (pts[i].y > p.y) != (pts[j].y > p.y) &&
			p.x < (pts[j].x-pts[i].x)*(p.y-pts[i].y)/(pts[j].y-pts[i].y)+pts[i].x {
			inside = !inside
		}
		j = i
	}
	return inside
}

func distanceToSegment(p, a, b point) float64 {
	dx := b.x - a.x
	dy := b.y - a.y
	if dx == 0 && dy == 0 {
		return math.Hypot(p.x-a.x, p.y-a.y)
	}
	t := ((p.x-a.x)*dx + (p.y-a.y)*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(p.x-(a.x+t*dx), p.y-(a.y+t*dy))
}

func blend(img *image.RGBA, x, y int, src color.RGBA) {
	dst := img.RGBAAt(x, y)
	sa := float64(src.A) / 255
	da := float64(dst.A) / 255
	outA := sa + da*(1-sa)
	if outA == 0 {
		return
	}
	out := color.RGBA{
		R: uint8((float64(src.R)*sa + float64(dst.R)*da*(1-sa)) / outA),
		G: uint8((float64(src.G)*sa + float64(dst.G)*da*(1-sa)) / outA),
		B: uint8((float64(src.B)*sa + float64(dst.B)*da*(1-sa)) / outA),
		A: uint8(outA * 255),
	}
	img.SetRGBA(x, y, out)
}
