package deps

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Verify target selection, not just host imports. Initializers in these
// packages survive dead-code elimination even when no native API uses them.
func TestNativePlatformDependencies(t *testing.T) {
	for _, target := range []string{"darwin", "windows", "linux"} {
		t.Run(target, func(t *testing.T) {
			cmd := exec.Command("go", "list", "-tags=", "-deps", "-f", "{{.ImportPath}}", mod+"/native/...")
			cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+target, "GOARCH=amd64", "GOWORK=off")
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			for _, root := range []string{"github.com/jezek/xgb", "github.com/godbus/dbus/v5"} {
				found := false
				for _, dep := range strings.Fields(string(out)) {
					if within(dep, root) {
						found = true
					}
				}
				if found != (target == "linux") {
					t.Errorf("%s dependency present=%v on %s", root, found, target)
				}
			}
		})
	}
}

func TestDefaultSVGDependencies(t *testing.T) {
	cmd := exec.Command("go", "list", "-tags=", "-deps", "-f", "{{.ImportPath}}", mod+"/ui/kit")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for _, dep := range strings.Fields(string(out)) {
		if within(dep, "golang.org/x/text/encoding") || dep == "golang.org/x/net/html/charset" || dep == "github.com/srwiley/oksvg" {
			t.Errorf("default kit imports legacy SVG dependency %s", dep)
		}
	}
}

func TestNativeAppDoesNotImportFallbackWidgets(t *testing.T) {
	for _, target := range []string{"darwin", "windows"} {
		cmd := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", gio+"/app")
		cmd.Env = append(os.Environ(), "GOOS="+target, "GOARCH=amd64", "CGO_ENABLED=0", "GOWORK=off")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v: %s", target, err, out)
		}
		for _, dep := range strings.Fields(string(out)) {
			if within(dep, gio+"/widget") || within(dep, gio+"/text") || within(dep, typesetting) {
				t.Errorf("%s app retains client-side title bar dependency %s", target, dep)
			}
		}
	}
}

func TestNoOpenGLDependencies(t *testing.T) {
	for _, target := range []string{"darwin", "linux", "windows"} {
		cmd := exec.Command("go", "list", "-tags=noopengl", "-deps", "-f", "{{.ImportPath}}", gio+"/gpu/headless")
		cmd.Env = append(os.Environ(), "GOOS="+target, "GOARCH=amd64", "CGO_ENABLED=0", "GOWORK=off")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v: %s", target, err, out)
		}
		for _, dep := range strings.Fields(string(out)) {
			if dep == gio+"/gpu/internal/opengl" || dep == gio+"/internal/egl" {
				t.Errorf("%s noopengl retains %s", target, dep)
			}
		}
	}
}

// The component fixtures use Go/text and local images. Keep unused global
// language registration and the HTTP client out of this representative client.
func TestComponentsOptionalDependencies(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", mod+"/examples/components").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, dep := range strings.Fields(string(out)) {
		if dep == "net/http" || dep == "github.com/alecthomas/chroma/v2/lexers" || dep == "html/template" || dep == "text/template" {
			t.Errorf("components unexpectedly includes %s", dep)
		}
	}
}

func TestAppDoesNotImportIDNA(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", gio+"/app").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, dep := range strings.Fields(string(out)) {
		if dep == "golang.org/x/net/idna" {
			t.Errorf("gio/app unexpectedly imports %s", dep)
		}
	}
}

func TestDarwinDefaultGPUExcludesOpenGL(t *testing.T) {
	cmd := exec.Command("go", "list", "-tags=", "-deps", "-f", "{{.ImportPath}}", gio+"/gpu")
	cmd.Env = append(os.Environ(), "GOOS=darwin", "GOARCH=arm64", "CGO_ENABLED=0", "GOWORK=off")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for _, dep := range strings.Fields(string(out)) {
		if dep == gio+"/gpu/internal/opengl" {
			t.Errorf("darwin default gio/gpu retains %s", dep)
		}
	}
}

func TestNoAutomationExcludesNet(t *testing.T) {
	// ui/window itself must not import net on any platform under noautomation;
	// on darwin the entire transitive closure is net-free (windows pulls net via
	// x/sys/windows, linux via xgb/dbus).
	for _, target := range []string{"darwin", "windows", "linux"} {
		cmd := exec.Command("go", "list", "-tags=noautomation", "-f", "{{range .Imports}}{{.}} {{end}}", mod+"/ui/window")
		cmd.Env = append(os.Environ(), "GOOS="+target, "GOARCH=amd64", "CGO_ENABLED=0", "GOWORK=off")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v: %s", target, err, out)
		}
		for _, dep := range strings.Fields(string(out)) {
			if dep == "net" {
				t.Errorf("%s noautomation ui/window directly imports %s", target, dep)
			}
		}
	}
	cmd := exec.Command("go", "list", "-tags=noautomation", "-deps", "-f", "{{.ImportPath}}", mod+"/ui/window")
	cmd.Env = append(os.Environ(), "GOOS=darwin", "GOARCH=arm64", "CGO_ENABLED=0", "GOWORK=off")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("darwin deps: %v: %s", err, out)
	}
	for _, dep := range strings.Fields(string(out)) {
		if dep == "net" {
			t.Errorf("darwin noautomation ui/window transitively imports %s", dep)
		}
	}
}
