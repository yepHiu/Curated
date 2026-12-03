package usercover

import (
	"image"
	"image/color"
	"testing"
)

// TestCropTwoByThree_LandscapeCenter 确认横图取最大 2:3 时裁在中间。
func TestCropTwoByThree_LandscapeCenter(t *testing.T) {
	src := solidImage(600, 300, color.NRGBA{R: 20, G: 40, B: 60, A: 255})
	cropped, err := CropTwoByThree(src, NormRect{X: 200.0 / 600.0, Y: 0, Width: 200.0 / 600.0, Height: 1})
	if err != nil {
		t.Fatal(err)
	}
	bounds := cropped.Bounds()
	if bounds.Dx() != 200 || bounds.Dy() != 300 {
		t.Fatalf("crop = %dx%d, want 200x300", bounds.Dx(), bounds.Dy())
	}
}

// TestCropTwoByThree_RejectsSquare 拒绝不是 2:3 的整图取景。
func TestCropTwoByThree_RejectsSquare(t *testing.T) {
	src := solidImage(400, 400, color.NRGBA{A: 255})
	if _, err := CropTwoByThree(src, NormRect{X: 0, Y: 0, Width: 1, Height: 1}); err == nil {
		t.Fatal("square crop should be invalid")
	}
}

// TestCompose_BakesDistinctFrames 确认两张帧会进入同一张合成图。
func TestCompose_BakesDistinctFrames(t *testing.T) {
	left := solidImage(40, 40, color.NRGBA{R: 255, A: 255})
	right := solidImage(40, 40, color.NRGBA{B: 255, A: 255})
	composed, err := Compose(128, 64, []Item{
		{Image: left, X: 0, Y: 12, W: 40, H: 40, Z: 1},
		{Image: right, X: 64, Y: 12, W: 40, H: 40, Z: 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	if r, _, _, _ := composed.At(4, 16).RGBA(); r>>8 != 255 {
		t.Fatalf("left pixel red = %d", r>>8)
	}
	if _, _, b, _ := composed.At(68, 16).RGBA(); b>>8 != 255 {
		t.Fatalf("right pixel blue = %d", b>>8)
	}
	encoded, err := EncodeJPEG(composed)
	if err != nil {
		t.Fatal(err)
	}
	if got := ContentType(encoded); got != "image/jpeg" {
		t.Fatalf("content type = %s", got)
	}
}

// solidImage 生成测试用纯色图。
func solidImage(width, height int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestComposeCenterCrop(t *testing.T) {
	wide := solidImage(120, 40, color.NRGBA{R: 255, A: 255})
	for x := 38; x < 82; x++ {
		for y := 0; y < 40; y++ {
			wide.SetNRGBA(x, y, color.NRGBA{G: 255, A: 255})
		}
	}
	result, err := Compose(128, 64, []Item{
		{Image: wide, W: 64, H: 64, CenterCrop: true},
		{Image: wide, X: 64, W: 64, H: 64},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, green, _, _ := result.At(2, 32).RGBA()
	red, _, _, _ := result.At(66, 32).RGBA()
	if green>>8 < 240 || red>>8 < 240 {
		t.Fatal("expected the collage to crop the red margin and the freeform image to preserve it")
	}
}
