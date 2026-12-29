package window

import "testing"

func TestPlatformHelpersSafeOnDesktop(t *testing.T) {
	SyncLocalTimezone()
	if IsTablet() {
		t.Fatal("expected IsTablet() == false on non-iOS desktop test runner")
	}
	if img, ok := SystemSymbol("", 24); ok || img != nil {
		t.Fatalf("empty symbol returned %v, %v", img, ok)
	}
	if img, ok := SystemSymbol("sidebar.left", 0); ok || img != nil {
		t.Fatalf("zero-pixel symbol returned %v, %v", img, ok)
	}
}
