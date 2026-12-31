package research

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/draw"
	"image/png"
)

// layoutPNG is a screenshot-like reconstruction from validated normalized geometry.
// No page pixels, images, fonts, text or HTML are ever copied from the provider.
func layoutPNG(nodes []Node) string {
	const w, h = 720, 480
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{246, 248, 250, 255}), image.Point{}, draw.Src)
	count := 0
	for _, n := range nodes {
		if n.Rect == nil || !n.Visible {
			continue
		}
		b := n.Rect
		rect := image.Rect(b.X*w/1000, b.Y*h/1000, (b.X+b.W)*w/1000, (b.Y+b.H)*h/1000).Intersect(img.Bounds())
		if rect.Empty() {
			continue
		}
		count++
		border := color.RGBA{203, 213, 225, 255}
		bg := color.RGBA{241, 245, 249, 255}
		if n.Guide || n.Tag == "button" || n.Tag == "a" || n.Role == "button" {
			border = color.RGBA{36, 112, 92, 255}
			bg = color.RGBA{208, 237, 226, 255}
		}
		if n.Masked || n.Tag == "img" || n.Tag == "svg" || n.Tag == "iframe" || n.Tag == "input" || n.Tag == "textarea" {
			border = color.RGBA{100, 116, 139, 255}
			bg = color.RGBA{188, 198, 211, 255}
		}
		// Only border for large containers, to keep nested structure visible.
		if rect.Dx()*rect.Dy() < w*h/8 {
			draw.Draw(img, rect, image.NewUniform(bg), image.Point{}, draw.Src)
		}
		for _, r := range []image.Rectangle{image.Rect(rect.Min.X, rect.Min.Y, rect.Max.X, rect.Min.Y+1), image.Rect(rect.Min.X, rect.Max.Y-1, rect.Max.X, rect.Max.Y), image.Rect(rect.Min.X, rect.Min.Y, rect.Min.X+1, rect.Max.Y), image.Rect(rect.Max.X-1, rect.Min.Y, rect.Max.X, rect.Max.Y)} {
			draw.Draw(img, r, image.NewUniform(border), image.Point{}, draw.Src)
		}
	}
	if count == 0 {
		return ""
	}
	var out bytes.Buffer
	if png.Encode(&out, img) != nil || out.Len() > 500000 {
		return ""
	}
	return base64.StdEncoding.EncodeToString(out.Bytes())
}
