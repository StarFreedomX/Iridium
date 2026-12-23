package icu

import "testing"

func TestPickAXPressIndex(t *testing.T) {
	pt := FloatPoint{X: 200, Y: 300}
	const limit = 250000.0

	cases := []struct {
		name  string
		chain []axAncestorNode
		want  int
	}{
		{
			name: "prefers enclosing AXLink over leaf AXStaticText",
			chain: []axAncestorNode{
				{Role: "AXStaticText", HasBounds: true, X: 190, Y: 292, W: 60, H: 18, CanPress: true},
				{Role: "AXLink", HasBounds: true, X: 185, Y: 288, W: 90, H: 24, CanPress: true},
			},
			want: 1,
		},
		{
			name: "the tile that fills a nameless Flutter button",
			chain: []axAncestorNode{
				{Role: "AXStaticText", HasBounds: true, X: 96, Y: 276, W: 568, H: 56, CanPress: true},
				{Role: "AXButton", HasBounds: true, X: 96, Y: 276, W: 568, H: 56, CanPress: true, Nameless: true},
			},
			want: 0,
		},
		{
			name: "a nameless Flutter button larger than the text in it",
			chain: []axAncestorNode{
				{Role: "AXStaticText", HasBounds: true, X: 112, Y: 292, W: 120, H: 24, CanPress: true},
				{Role: "AXButton", HasBounds: true, X: 96, Y: 276, W: 568, H: 56, CanPress: true, Nameless: true},
			},
			want: 1,
		},
		{
			name: "a link its text fills",
			chain: []axAncestorNode{
				{Role: "AXStaticText", HasBounds: true, X: 185, Y: 288, W: 90, H: 24, CanPress: true},
				{Role: "AXLink", HasBounds: true, X: 185, Y: 288, W: 90, H: 24, CanPress: true},
			},
			want: 1,
		},
		{
			name: "a picture in a cell, not the cell",
			chain: []axAncestorNode{
				{Role: "AXGroup", HasBounds: true, X: 193, Y: 293, W: 14, H: 14, CanPress: true},
				{Role: "AXCell", HasBounds: true, X: 180, Y: 280, W: 40, H: 40, CanPress: true},
			},
			want: 0,
		},
		{
			name: "a cell with nothing pressable at the point",
			chain: []axAncestorNode{
				{Role: "AXStaticText", HasBounds: true, X: 193, Y: 293, W: 14, H: 14},
				{Role: "AXCell", HasBounds: true, X: 180, Y: 280, W: 40, H: 40, CanPress: true},
			},
			want: 1,
		},
		{
			name: "skips geometry-less leaf to reach bounded AXButton parent",
			chain: []axAncestorNode{
				{Role: "AXStaticText", HasBounds: false, CanPress: false},
				{Role: "AXGroup", HasBounds: false, CanPress: false},
				{Role: "AXButton", HasBounds: true, X: 180, Y: 280, W: 80, H: 36, CanPress: true},
			},
			want: 2,
		},
		{
			name: "reaches deeply nested control past 5 wrappers",
			chain: []axAncestorNode{
				{Role: "AXStaticText", HasBounds: true, X: 195, Y: 295, W: 20, H: 14, CanPress: false},
				{Role: "AXGroup", HasBounds: true, X: 190, Y: 290, W: 50, H: 22, CanPress: false},
				{Role: "AXGroup", HasBounds: true, X: 188, Y: 288, W: 60, H: 26, CanPress: false},
				{Role: "AXGroup", HasBounds: true, X: 186, Y: 286, W: 70, H: 30, CanPress: false},
				{Role: "AXGroup", HasBounds: true, X: 184, Y: 284, W: 80, H: 32, CanPress: false},
				{Role: "AXGroup", HasBounds: true, X: 182, Y: 282, W: 90, H: 34, CanPress: false},
				{Role: "AXRadioButton", HasBounds: true, X: 180, Y: 280, W: 120, H: 38, CanPress: true},
			},
			want: 6,
		},
		{
			name: "rejects empty AXToolbar and AXTabGroup background even when advertising AXPress",
			chain: []axAncestorNode{
				{Role: "AXToolbar", HasBounds: true, X: 78, Y: 80, W: 206, H: 788, CanPress: true},
				{Role: "AXWindow", HasBounds: true, X: 72, Y: 38, W: 1329, H: 836, CanPress: false},
			},
			want: -1,
		},
		{
			name: "rejects text entry fields so mouse click places caret",
			chain: []axAncestorNode{
				{Role: "AXSearchField", HasBounds: true, X: 150, Y: 285, W: 240, H: 30, CanPress: true},
			},
			want: -1,
		},
		{
			name: "stops when ancestor exceeds quarter-window area limit",
			chain: []axAncestorNode{
				{Role: "AXStaticText", HasBounds: true, X: 195, Y: 295, W: 40, H: 16, CanPress: false},
				{Role: "AXGroup", HasBounds: true, X: 0, Y: 0, W: 800, H: 600, CanPress: true},
				{Role: "AXButton", HasBounds: true, X: 180, Y: 280, W: 80, H: 36, CanPress: true},
			},
			want: -1,
		},
	}

	for _, tc := range cases {
		if got := pickAXPressIndex(tc.chain, pt, limit); got != tc.want {
			t.Errorf("%s: pickAXPressIndex() = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestDarwinRuneKeyBijectionAndGeckoRegression(t *testing.T) {
	type pair struct {
		vk    uint16
		shift bool
	}
	seen := make(map[pair]rune, 95)
	for r := rune(0x20); r <= 0x7E; r++ {
		vk, shift := darwinRuneKey(r)
		if vk >= 0x80 {
			t.Fatalf("printable ASCII %q (%#x) mapped to unmapped keycode %#x", r, r, vk)
		}
		if vk == 0x00 && r != 'a' && r != 'A' {
			t.Fatalf("rune %q mapped to kVK_ANSI_A (0x00), which causes Gecko to type 'a'", r)
		}
		p := pair{vk: vk, shift: shift}
		if prev, dup := seen[p]; dup {
			t.Fatalf("duplicate (vk=%#x, shift=%v) for %q and %q", vk, shift, prev, r)
		}
		seen[p] = r
	}
	if len(seen) != 95 {
		t.Fatalf("expected 95 distinct printable ASCII mappings, got %d", len(seen))
	}

	// Verify representative URL runes from Makino's Zen address-bar report.
	for _, r := range "https://codeup.aliyun.com/repo?tab=keys&id=42#top" {
		vk, _ := darwinRuneKey(r)
		if vk == 0x00 && r != 'a' {
			t.Fatalf("URL rune %q unexpectedly mapped to 0x00 ('a')", r)
		}
	}
	if vk, shift := darwinRuneKey(':'); vk != 0x29 || !shift {
		t.Fatalf("':' mapped to (vk=%#x, shift=%v), want (0x29, true)", vk, shift)
	}
	if vk, shift := darwinRuneKey('/'); vk != 0x2C || shift {
		t.Fatalf("'/' mapped to (vk=%#x, shift=%v), want (0x2C, false)", vk, shift)
	}
	if vk, shift := darwinRuneKey('\n'); vk != 0x24 || shift {
		t.Fatalf("'\\n' mapped to (vk=%#x, shift=%v), want (0x24, false)", vk, shift)
	}
	for _, r := range []rune{'中', 'é', '🚀'} {
		if vk, shift := darwinRuneKey(r); vk != 0xFF || shift {
			t.Fatalf("non-ASCII %q mapped to (vk=%#x, shift=%v), want (0xFF, false)", r, vk, shift)
		}
	}
}

func TestSpliceUTF16Range(t *testing.T) {
	// Empty value insertion
	if got, caret, ok := spliceUTF16Range("", 0, 0, "ssh-ed25519 AAAA"); !ok || got != "ssh-ed25519 AAAA" || caret != 16 {
		t.Fatalf("empty splice: got=%q caret=%d ok=%v", got, caret, ok)
	}
	// Replace-all after Cmd+A
	oldURL := "https://github.com/trycua/cua"
	if got, caret, ok := spliceUTF16Range(oldURL, 0, int64(len(oldURL)), "https://codeup.aliyun.com"); !ok || got != "https://codeup.aliyun.com" || caret != 25 {
		t.Fatalf("select-all splice: got=%q caret=%d ok=%v", got, caret, ok)
	}
	// Surrogate-pair emoji (2 UTF-16 code units) + CJK mid-string splice
	// "A🚀中B": 'A'(1) + '🚀'(2) + '中'(1) + 'B'(1) = 5 UTF-16 units; replace '中' at [3, len=1]
	if got, caret, ok := spliceUTF16Range("A🚀中B", 3, 1, "文!"); !ok || got != "A🚀文!B" || caret != 5 {
		t.Fatalf("surrogate splice: got=%q caret=%d ok=%v", got, caret, ok)
	}
	// Out-of-bounds rejection
	if _, _, ok := spliceUTF16Range("abc", 2, 3, "x"); ok {
		t.Fatal("expected out-of-bounds CFRange to return ok=false")
	}
}
