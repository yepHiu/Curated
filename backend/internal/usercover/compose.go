// Package usercover 把已有萃取帧合成为作品封面，并裁出墙卡使用的 2:3 区域。
// 合成结果是真实图片，供现有 cover / thumb 地址和派生图缓存使用。
package usercover

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"math"
	"sort"

	"github.com/disintegration/imaging"
	_ "golang.org/x/image/webp"
)

const (
	// MinCropWidth 是墙卡裁切的最短像素边，避免缩成不可读的细条。
	MinCropWidth = 32
	// MinCropHeight 与 2:3 对应，32 宽至少 48 高。
	MinCropHeight = 48
	// MaxCanvasEdge 限制自由排版画布，避免一次解码超过图片管线的像素上限。
	MaxCanvasEdge = 4096
	// MinCanvasEdge 保证画布还能放下可辨认的帧。
	MinCanvasEdge = 64
	// MinItemEdge 是单张帧在画布上的最短边。
	MinItemEdge = 16
	// MaxItems 是一次合成允许的帧数。
	MaxItems = 8
	// MinItems 是进入自由排版所需的最少帧数。
	MinItems = 2
	// MaxPixels 与其它图片管线一致，拒绝超大解码。
	MaxPixels   = 24_000_000
	jpegQuality = 90
	aspect      = 2.0 / 3.0
	aspectSlack = 0.02
)

// ErrInvalid 表示取景或排版无法生成合法封面。
var ErrInvalid = errors.New("invalid user cover image")

// NormRect 是相对整张图的取景框，x/y/width/height 都在 0 到 1。
type NormRect struct {
	X      float64
	Y      float64
	Width  float64
	Height float64
}

// Item 是画布上的一张帧。坐标和尺寸使用画布像素，Z 小的先画。
type Item struct {
	CenterCrop    bool
	Image         image.Image
	X, Y, W, H, Z int
}

// Decode 解码萃取帧原图，并拒绝空图和超大像素。
func Decode(blob []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(blob))
	if err != nil {
		return nil, ErrInvalid
	}
	b := img.Bounds()
	if b.Dx() < 1 || b.Dy() < 1 || b.Dx()*b.Dy() > MaxPixels {
		return nil, ErrInvalid
	}
	return img, nil
}

// ContentType 识别封面原图的媒体类型，无法识别时按 PNG 保存。
func ContentType(blob []byte) string {
	if len(blob) >= 3 && blob[0] == 0xff && blob[1] == 0xd8 {
		return "image/jpeg"
	}
	if len(blob) >= 8 && bytes.Equal(blob[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return "image/png"
	}
	if len(blob) >= 6 && (bytes.HasPrefix(blob, []byte("GIF87a")) || bytes.HasPrefix(blob, []byte("GIF89a"))) {
		return "image/gif"
	}
	if len(blob) >= 12 && bytes.Equal(blob[:4], []byte("RIFF")) && bytes.Equal(blob[8:12], []byte("WEBP")) {
		return "image/webp"
	}
	return "image/png"
}

// Extension 把封面媒体类型换成缓存文件后缀。
func Extension(mime string) string {
	switch mime {
	case "image/jpeg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	default:
		return ".png"
	}
}

// CropTwoByThree 按归一化取景框裁出接近 2:3 的区域。
func CropTwoByThree(src image.Image, crop NormRect) (image.Image, error) {
	rect, err := pixelCrop(src.Bounds(), crop)
	if err != nil {
		return nil, err
	}
	return imaging.Crop(src, rect), nil
}

// Compose 把多张帧画进同一张不透明封面，空隙使用资料库深色底。
func Compose(width, height int, items []Item) (image.Image, error) {
	if width < MinCanvasEdge || height < MinCanvasEdge || width > MaxCanvasEdge || height > MaxCanvasEdge {
		return nil, ErrInvalid
	}
	if width*height > MaxPixels || len(items) < MinItems || len(items) > MaxItems {
		return nil, ErrInvalid
	}
	ordered := append([]Item(nil), items...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].Z < ordered[j].Z })
	canvas := imaging.New(width, height, color.NRGBA{R: 0x14, G: 0x18, B: 0x26, A: 0xff})
	for _, item := range ordered {
		if item.Image == nil || item.W < MinItemEdge || item.H < MinItemEdge {
			return nil, ErrInvalid
		}
		if item.X < 0 || item.Y < 0 || item.X+item.W > width || item.Y+item.H > height {
			return nil, ErrInvalid
		}
		var fitted *image.NRGBA
		if item.CenterCrop {
			fitted = imaging.Fill(item.Image, item.W, item.H, imaging.Center, imaging.Lanczos)
		} else {
			fitted = imaging.Resize(item.Image, item.W, item.H, imaging.Lanczos)
		}
		canvas = imaging.Paste(canvas, fitted, image.Pt(item.X, item.Y))
	}
	return canvas, nil
}

// EncodeJPEG 把详情图或墙卡图编码为适中体积的 JPEG。
func EncodeJPEG(img image.Image) ([]byte, error) {
	if img == nil || img.Bounds().Dx() < 1 || img.Bounds().Dy() < 1 {
		return nil, ErrInvalid
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// pixelCrop 把归一化取景换成像素矩形，并要求结果保持 2:3。
func pixelCrop(bounds image.Rectangle, crop NormRect) (image.Rectangle, error) {
	if !finitePositive(crop.Width) || !finitePositive(crop.Height) || math.IsNaN(crop.X) || math.IsNaN(crop.Y) {
		return image.Rectangle{}, ErrInvalid
	}
	if crop.X < -1e-4 || crop.Y < -1e-4 || crop.X+crop.Width > 1+1e-4 || crop.Y+crop.Height > 1+1e-4 {
		return image.Rectangle{}, ErrInvalid
	}
	dx, dy := bounds.Dx(), bounds.Dy()
	if dx < MinCropWidth || dy < MinCropHeight {
		return image.Rectangle{}, ErrInvalid
	}
	x := bounds.Min.X + int(math.Round(clamp01(crop.X)*float64(dx)))
	y := bounds.Min.Y + int(math.Round(clamp01(crop.Y)*float64(dy)))
	pw := int(math.Round(crop.Width * float64(dx)))
	ph := int(math.Round(crop.Height * float64(dy)))
	if x+pw > bounds.Max.X {
		pw = bounds.Max.X - x
	}
	if y+ph > bounds.Max.Y {
		ph = bounds.Max.Y - y
	}
	targetH := int(math.Round(float64(pw) * 3 / 2))
	if targetH-ph <= 2 && ph-targetH <= 2 && y+targetH <= bounds.Max.Y {
		ph = targetH
	}
	if pw < MinCropWidth || ph < MinCropHeight || x < bounds.Min.X || y < bounds.Min.Y {
		return image.Rectangle{}, ErrInvalid
	}
	ratio := float64(pw) / float64(ph)
	if math.Abs(ratio-aspect) > aspect*aspectSlack {
		return image.Rectangle{}, ErrInvalid
	}
	return image.Rect(x, y, x+pw, y+ph), nil
}

// finitePositive 判断取景边长是可用的正数。
func finitePositive(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value > 0
}

// clamp01 把略微越界的归一化坐标收进图片内。
func clamp01(value float64) float64 {
	if value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}
