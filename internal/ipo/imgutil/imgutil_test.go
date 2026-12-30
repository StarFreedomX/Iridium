package imgutil

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
)

func fillRect(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	draw.Draw(img, r.Intersect(img.Bounds()), image.NewUniform(c), image.Point{}, draw.Src)
}

func TestTargetPatchIgnoresNearbyBannerAndStatusBar(t *testing.T) {
	bounds := image.Rect(0, 0, 1080, 2400)
	base := image.NewRGBA(bounds)
	fillRect(base, bounds, color.RGBA{250, 250, 252, 255})

	// Compact toolbar button near top (below 124px punch-hole status bar): x=880..980, y=136..184.
	btn := image.Rect(880, 136, 980, 184)
	fillRect(base, btn, color.RGBA{24, 118, 242, 255})

	pr := TargetPatchRectForBox(bounds, btn)
	if pr.Min.Y < 124 {
		t.Fatalf("patch %v intruded into top status bar (<124px)", pr)
	}
	if pr.Dx() > 200 {
		t.Fatalf("compact button patch %v too wide (%dpx)", pr, pr.Dx())
	}
	exp, ok := TargetPatchAt(base, pr)
	if !ok {
		t.Fatal("TargetPatchAt failed")
	}

	// Mutate status bar (y=0..120) and a wide notification/badge 150px to the left (x=120..700, y=130..240).
	withBanner := image.NewRGBA(bounds)
	copy(withBanner.Pix, base.Pix)
	fillRect(withBanner, image.Rect(0, 0, 1080, 120), color.RGBA{10, 10, 10, 255})
	fillRect(withBanner, image.Rect(120, 130, 700, 240), color.RGBA{220, 40, 40, 255})
	cur, ok := TargetPatchAt(withBanner, pr)
	if !ok || PatchChanged(cur, exp) {
		t.Fatalf("unrelated status bar / nearby banner falsely triggered PatchChanged on %v", pr)
	}

	// Mutating the button itself must trigger PatchChanged.
	fillRect(withBanner, btn, color.RGBA{240, 240, 240, 255})
	cur2, _ := TargetPatchAt(withBanner, pr)
	if !PatchChanged(cur2, exp) {
		t.Fatal("expected button disappearance to trigger PatchChanged")
	}

	// Full-width U list row (>60% screen width) retains wide horizontal band for scroll safety.
	rowPatch := TargetPatchRectForBox(bounds, image.Rect(0, 600, 1080, 740))
	if rowPatch.Dx() < 500 {
		t.Fatalf("expected wide row band for full-width control, got %v", rowPatch)
	}
}

func TestIsBlankFrameAndStatusBarSettle(t *testing.T) {
	bounds := image.Rect(0, 0, 1080, 2400)
	splash := image.NewRGBA(bounds)
	fillRect(splash, bounds, color.RGBA{255, 255, 255, 255})
	// Dark status bar and bottom gesture pill on a white cold-start StartingWindow.
	fillRect(splash, image.Rect(0, 0, 1080, 110), color.RGBA{20, 20, 20, 255})
	fillRect(splash, image.Rect(380, 2360, 700, 2380), color.RGBA{30, 30, 30, 255})
	if !IsBlankFrame(splash) {
		t.Fatal("expected cold-start white splash with system bars to be detected as blank")
	}

	// Status-bar network-speed / clock change alone must not prevent FramesAlike from settling.
	splash2 := image.NewRGBA(bounds)
	copy(splash2.Pix, splash.Pix)
	fillRect(splash2, image.Rect(700, 20, 960, 90), color.RGBA{255, 255, 255, 255})
	if !FramesAlike(splash, splash2) {
		t.Fatal("status-bar ticker change should not break FramesAlike")
	}

	// Real page content must not be treated as blank.
	page := image.NewRGBA(bounds)
	copy(page.Pix, splash.Pix)
	fillRect(page, image.Rect(60, 240, 1020, 520), color.RGBA{32, 110, 230, 255})
	fillRect(page, image.Rect(60, 580, 1020, 920), color.RGBA{230, 235, 242, 255})
	if IsBlankFrame(page) {
		t.Fatal("real UI page misclassified as blank frame")
	}
}
