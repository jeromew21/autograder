package main

import (
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"os"
)

func drawRectOutline(img draw.Image, r image.Rectangle, c color.Color, thickness int) {
	// Top and bottom edges
	draw.Draw(img, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+thickness), &image.Uniform{c}, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(r.Min.X, r.Max.Y-thickness, r.Max.X, r.Max.Y), &image.Uniform{c}, image.Point{}, draw.Src)
	// Left and right edges
	draw.Draw(img, image.Rect(r.Min.X, r.Min.Y, r.Min.X+thickness, r.Max.Y), &image.Uniform{c}, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(r.Max.X-thickness, r.Min.Y, r.Max.X, r.Max.Y), &image.Uniform{c}, image.Point{}, draw.Src)
}

func saveAnnotatedImage(inPath, outPath string, result GradingResult) error {
	f, err := os.Open(inPath)
	if err != nil {
		return err
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return err
	}

	bounds := src.Bounds()
	canvas := image.NewRGBA(bounds)
	draw.Draw(canvas, bounds, src, bounds.Min, draw.Src)

	w, h := float64(bounds.Dx()), float64(bounds.Dy())
	for _, p := range result.Problems {
		if len(p.Box) != 4 {
			continue
		}
		// Convert normalized [ymin, xmin, ymax, xmax] (0-1000) to pixels
		rect := image.Rect(
			int(float64(p.Box[1])/1000.0*w),
			int(float64(p.Box[0])/1000.0*h),
			int(float64(p.Box[3])/1000.0*w),
			int(float64(p.Box[2])/1000.0*h),
		)

		c := color.RGBA{0, 200, 0, 255} // Green = correct
		if !p.IsCorrect {
			c = color.RGBA{220, 0, 0, 255} // Red = incorrect
		} else if p.LowConfidence {
			c = color.RGBA{240, 160, 0, 255} // Orange = needs review
		}

		drawRectOutline(canvas, rect, c, 4)
	}

	out, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer out.Close()

	return jpeg.Encode(out, canvas, &jpeg.Options{Quality: 85})
}
