package icu

import "testing"

func TestWinHelpers(t *testing.T) {
	for _, cls := range []string{
		"Chrome_WidgetWin_1",
		"MozillaWindowClass",
		"WinUIDesktopWin32WindowClass",
		"HwndWrapper[DefaultDomain;;1234]",
		"Qt652QWindowIcon",
	} {
		if !isModernWindowClass(cls) {
			t.Errorf("expected %q to be recognized as modern window class", cls)
		}
	}
	if isModernWindowClass("Notepad") || isModernWindowClass("#32768") {
		t.Error("classic Win32 classes should not be marked modern")
	}

	if !isWinPopupCandidate("#32768", false, true, winStylePopup, 0) {
		t.Error("expected same-PID #32768 context menu to match popup candidate")
	}
	if !isWinPopupCandidate("Chrome_WidgetWin_2", false, true, winStylePopup, winExToolWindow|winExNoActivate) {
		t.Error("expected Chromium popup menu HWND to match popup candidate")
	}
	if isWinPopupCandidate("Chrome_WidgetWin_1", false, true, 0x14CF0000, winExAppWindow) {
		t.Error("independent main browser window of same PID must not be treated as popup")
	}
	if isWinPopupCandidate(winPointerClsName, true, true, winStylePopup, winExToolWindow) {
		t.Error("ICU pointer overlay must never be treated as target popup")
	}

	pt := FloatPoint{X: 300, Y: 200}
	chain := []uiaAncestorNode{
		{ControlType: 50020, HasBounds: true, X: 290, Y: 192, W: 40, H: 16, ActionMethod: "uia_invoke"},
		{ControlType: 50026, HasBounds: false},
		{ControlType: 50000, IsKnownAction: true, HasBounds: true, X: 280, Y: 185, W: 90, H: 32, ActionMethod: "uia_invoke"},
	}
	if got := pickUIAPressIndex(chain, pt, 200000); got != 2 {
		t.Fatalf("pickUIAPressIndex = %d, want 2 (enclosing Button)", got)
	}
}

func TestWheelHelpers(t *testing.T) {
	for _, cls := range []string{"Chrome_WidgetWin_0", "Chrome_WidgetWin_1", "Chrome_RenderWidgetHostHWND"} {
		if !isChromiumWindowClass(cls) {
			t.Errorf("expected %q to be recognized as Chromium class", cls)
		}
	}
	for _, cls := range []string{"WinUIDesktopWin32WindowClass", "MozillaWindowClass", "Notepad"} {
		if isChromiumWindowClass(cls) {
			t.Errorf("did not expect %q to be recognized as Chromium class", cls)
		}
	}
	if isWinPopupCandidate(winWheelHelperClsName, true, true, winStylePopup, winExToolWindow|winExNoActivate) {
		t.Error("wheel helper window must never be treated as target popup")
	}

	if nx, ny, clean := pickWheelHelperPoint(100, 200, 300, 400, 1, nil); !clean || nx != 100 || ny != 200 {
		t.Fatalf("far cursor: got (%d,%d,%v), want (100,200,true)", nx, ny, clean)
	}
	if nx, ny, clean := pickWheelHelperPoint(100, 200, 100, 200, 1, func(x, y int32) bool { return true }); !clean || nx != 102 || ny != 200 {
		t.Fatalf("cursor on target: got (%d,%d,%v), want (102,200,true)", nx, ny, clean)
	}
	if nx, ny, clean := pickWheelHelperPoint(100, 200, 101, 200, 1, func(x, y int32) bool { return true }); !clean || nx != 98 || ny != 200 {
		t.Fatalf("cursor adjacent right: got (%d,%d,%v), want (98,200,true)", nx, ny, clean)
	}
	if nx, ny, clean := pickWheelHelperPoint(100, 200, 100, 200, 1, func(x, y int32) bool { return x != 102 || y != 200 }); !clean || nx != 98 || ny != 200 {
		t.Fatalf("first neighbor rejected: got (%d,%d,%v), want (98,200,true)", nx, ny, clean)
	}
	if nx, ny, clean := pickWheelHelperPoint(100, 200, 100, 200, 1, func(x, y int32) bool { return false }); clean || nx != 100 || ny != 200 {
		t.Fatalf("all neighbors rejected: got (%d,%d,%v), want (100,200,false)", nx, ny, clean)
	}
}
