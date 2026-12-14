// SPDX-License-Identifier: Unlicense OR MIT

//go:build noopengl || ((darwin || ios) && !nometal)

package gpu

import (
	"testing"

	"github.com/dyike/keel/gio/gpu/internal/driver"
)

func TestNoOpenGLRegistration(t *testing.T) {
	if driver.NewOpenGLDevice != nil {
		t.Fatal("OpenGL backend should not be registered")
	}
	if g, err := New(OpenGL{}); err == nil || g != nil {
		t.Fatalf("disabled backend: gpu=%v err=%v", g, err)
	}
}
