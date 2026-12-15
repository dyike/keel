package gogio

import (
	"debug/buildinfo"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestMacPackageHonorsCGOEnabled(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a macOS app")
	}
	for _, cgo := range []string{"0", "1"} {
		t.Run("CGO_ENABLED="+cgo, func(t *testing.T) {
			dest := filepath.Join(t.TempDir(), "Hello.app")
			err := Run([]string{"-target", "macos", "-arch", runtime.GOARCH, "-appid", "dev.keel.hello", "-o", dest, "../../examples/hello"}, Options{
				Env: append(os.Environ(), "GOWORK=off", "GOFLAGS=", "CGO_ENABLED="+cgo),
			})
			if err != nil {
				t.Fatal(err)
			}
			info, err := buildinfo.ReadFile(filepath.Join(dest, "Contents", "MacOS", "Hello"))
			if err != nil {
				t.Fatal(err)
			}
			for _, setting := range info.Settings {
				if setting.Key == "CGO_ENABLED" {
					if setting.Value != cgo {
						t.Errorf("packaged CGO_ENABLED=%s, want %s", setting.Value, cgo)
					}
					return
				}
			}
			t.Fatal("missing CGO_ENABLED in build info")
		})
	}
}
