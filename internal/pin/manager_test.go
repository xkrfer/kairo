package pin

import "testing"

func TestClampOpacityRange(t *testing.T) {
	if got := clampOpacity(0); got != 0.1 {
		t.Fatalf("clampOpacity(0) = %v", got)
	}
	if got := clampOpacity(0.55); got != 0.55 {
		t.Fatalf("clampOpacity(0.55) = %v", got)
	}
	if got := clampOpacity(2); got != 1.0 {
		t.Fatalf("clampOpacity(2) = %v", got)
	}
}

func TestClampZoomRange(t *testing.T) {
	if got := clampZoom(0.01); got != 0.2 {
		t.Fatalf("clampZoom lower = %v", got)
	}
	if got := clampZoom(99); got != 4.0 {
		t.Fatalf("clampZoom upper = %v", got)
	}
	if got := clampZoom(1.5); got != 1.5 {
		t.Fatalf("clampZoom(1.5) = %v", got)
	}
}

func TestScrollZoomDirection(t *testing.T) {
	if scrollZoomFactor(-40) <= 1 {
		t.Fatal("scrolling up must zoom in")
	}
	if scrollZoomFactor(40) >= 1 {
		t.Fatal("scrolling down must zoom out")
	}
}
