//go:build !js

package main

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dyike/keel/ui/theme"
	"github.com/dyike/keel/ui/window"
)

type matrixImage struct{ Name, File string }

// Each case builds fresh state so themes and viewports cannot inherit layout.
func renderMatrix(dir string) error {
	oldMotion := theme.ReducedMotion
	theme.SetReducedMotion(true)
	defer theme.SetReducedMotion(oldMotion)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	old := theme.Current()
	defer theme.Apply(old)
	sort.Slice(demoSections, func(i, j int) bool { return demoSections[i].name < demoSections[j].name })
	var images []matrixImage
	for _, section := range demoSections {
		for _, mode := range []string{"light", "dark"} {
			for _, width := range []int{320, 680} {
				for _, scale := range []int{1, 2} {
					if mode == "light" {
						theme.Apply(theme.Light())
					} else {
						theme.Apply(theme.Dark())
					}
					name := fmt.Sprintf("%s-%s-%d-%dx", section.name, mode, width, scale)
					file := name + ".png"
					if err := window.ScreenshotAtScale(section.build(), width, 1040, float32(scale), filepath.Join(dir, file)); err != nil {
						return fmt.Errorf("%s: %w", name, err)
					}
					images = append(images, matrixImage{Name: name, File: file})
				}
			}
		}
		fmt.Println("rendered", section.name)
	}
	f, err := os.Create(filepath.Join(dir, "index.html"))
	if err != nil {
		return err
	}
	_, err = f.WriteString(renderMatrixHTML(images))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func renderMatrixHTML(images []matrixImage) string {
	var b strings.Builder
	b.WriteString(`<!doctype html><meta charset="utf-8"><title>Keel component matrix</title>
<style>body{font:14px system-ui;background:#ddd}main{display:flex;flex-wrap:wrap;gap:16px}figure{margin:0}img{width:320px;height:auto;display:block}figcaption{padding:8px 0}</style>
<h1>Keel component matrix</h1><p>Reduced-motion first-frame screenshots; inspect interactions separately. Each image links to its full resolution.</p><main>
`)
	for _, img := range images {
		name := html.EscapeString(img.Name)
		file := html.EscapeString(img.File)
		fmt.Fprintf(&b, `<figure><figcaption>%s</figcaption><a href="%s"><img loading="lazy" src="%s" alt="%s"></a></figure>`, name, file, file, name)
	}
	b.WriteString(`</main>`)
	return b.String()
}
