package el

import (
	"fmt"
	"image/color"
	"runtime"
	"strconv"
	"testing"
	"time"
	"unsafe"

	"github.com/dyike/keel/ui/core"
	"github.com/dyike/keel/ui/internal/uitest"
)

// newDashboard33kView builds a 3,000-row dashboard with ~33,000+ elements
// (each row has a container + 5 cells x 2 nodes = 11 elements/row => 33,000+ nodes).
func newDashboard33kView() View {
	type rowData struct {
		id     string
		name   string
		region string
		status string
		metric string
	}
	rows := make([]rowData, 3000)
	statuses := [3]string{"Healthy", "Degraded", "Idle"}
	regions := [4]string{"us-east", "eu-west", "ap-east", "us-west"}
	for i := range rows {
		rows[i] = rowData{
			id:     strconv.Itoa(10000 + i),
			name:   fmt.Sprintf("service-worker-%04d", i),
			region: regions[i%len(regions)],
			status: statuses[i%len(statuses)],
			metric: fmt.Sprintf("%.1f ms", 1.2+float64(i%90)*0.3),
		}
	}
	hoverBg := color.NRGBA{R: 235, G: 242, B: 255, A: 255}
	rowBg := color.NRGBA{R: 250, G: 250, B: 252, A: 255}
	return ViewFunc(func(cx *Context) Element {
		children := make([]Element, len(rows))
		for i := range rows {
			r := &rows[i]
			children[i] = Div().Row().H(Dp(32)).Px(12).Gap(12).Items(Center).Bg(rowBg).
				Hover(func(s *Style) { s.Bg(hoverBg) }).
				OnClick(func() {}).
				Children([]Element{
					Div().W(Dp(72)).Child(Text(r.id)),
					Div().W(Dp(180)).Child(Text(r.name)),
					Div().W(Dp(90)).Child(Text(r.region)),
					Div().W(Dp(90)).Child(Text(r.status)),
					Div().W(Dp(90)).Child(Text(r.metric)),
				})
		}
		return Div().Flex(1).ScrollY().Children(children)
	})
}

func countNodes(n *Node) int {
	if n == nil {
		return 0
	}
	total := 1
	for _, c := range n.children {
		total += countNodes(c.node())
	}
	return total
}

func BenchmarkDashboard33k_Hover(b *testing.B) {
	now := time.Unix(1000, 0)
	root := Root(newDashboard33kView())
	root.RetainFrames()
	h := uitest.NewFunc(func(gtx core.C) {
		gtx.Now = now
		root.Layout(gtx)
	})
	// Warm up initial layout & glyph caches.
	h.Frame()
	h.Frame()

	nodes := countNodes(root.mainTree)
	states := len(root.store.states)
	b.ReportMetric(float64(nodes), "nodes")
	b.ReportMetric(float64(states), "states")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		now = now.Add(16 * time.Millisecond)
		y := float32(16 + (i%12)*32)
		h.Move(120, y)
	}
}

func BenchmarkDashboard33k_FlingScroll(b *testing.B) {
	now := time.Unix(2000, 0)
	root := Root(newDashboard33kView())
	root.RetainFrames()
	h := uitest.NewFunc(func(gtx core.C) {
		gtx.Now = now
		root.Layout(gtx)
	})
	h.Frame()
	h.Frame()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		now = now.Add(16 * time.Millisecond)
		h.Scroll(200, 200, 64)
	}
}

func TestDashboard33k_RetainedHoverAndScroll(t *testing.T) {
	now := time.Unix(3000, 0)
	var renders, clicks int
	hoverBg := color.NRGBA{R: 235, G: 242, B: 255, A: 255}
	rowBg := color.NRGBA{R: 250, G: 250, B: 252, A: 255}
	view := ViewFunc(func(cx *Context) Element {
		renders++
		children := make([]Element, 200)
		for i := range children {
			children[i] = Div().Row().H(Dp(32)).Px(12).Bg(rowBg).
				Hover(func(s *Style) { s.Bg(hoverBg) }).
				OnClick(func() { clicks++ }).
				Child(Text(strconv.Itoa(i)))
		}
		return Div().Flex(1).ScrollY().Children(children)
	})
	root := Root(view)
	root.RetainFrames()
	h := uitest.NewFunc(func(gtx core.C) {
		gtx.Now = now
		root.Layout(gtx)
	})
	h.Frame()
	if !root.mainTree.monotonicY {
		t.Fatal("expected monotonicY culling on vertical ScrollY container")
	}
	baseRenders := renders

	// Pointer moves and hover fades repaint the retained tree without Render().
	for i := range 5 {
		now = now.Add(16 * time.Millisecond)
		h.Move(80, float32(16+i*32))
	}
	if renders != baseRenders {
		t.Fatalf("hover moves triggered %d extra renders, want 0", renders-baseRenders)
	}

	// Scrolling repaints the retained tree without Render() and advances scrollY.
	beforeScroll := root.store.of(root.mainTree).scrollY
	for range 4 {
		now = now.Add(16 * time.Millisecond)
		h.Scroll(80, 120, 64)
	}
	if renders != baseRenders {
		t.Fatalf("scroll triggered %d extra renders, want 0", renders-baseRenders)
	}
	if afterScroll := root.store.of(root.mainTree).scrollY; afterScroll <= beforeScroll {
		t.Fatalf("scrollY did not advance: before=%d after=%d", beforeScroll, afterScroll)
	}

	// Clicking a row invokes OnClick and triggers a full Render().
	now = now.Add(16 * time.Millisecond)
	h.Click(80, 48)
	if clicks != 1 {
		t.Fatalf("got %d clicks, want 1", clicks)
	}
	if renders <= baseRenders {
		t.Fatalf("click callback did not trigger full render (renders=%d, base=%d)", renders, baseRenders)
	}
}

func TestDashboard33k_MemoryBaseline(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	now := time.Unix(3000, 0)
	root := Root(newDashboard33kView())
	root.RetainFrames()
	h := uitest.NewFunc(func(gtx core.C) {
		gtx.Now = now
		root.Layout(gtx)
	})
	h.Frame()
	h.Frame()
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	t.Logf("sizeof: Node=%d Style=%d textStyle=%d GlassSurface=%d elemState=%d DivEl=%d TextEl=%d",
		unsafe.Sizeof(Node{}), unsafe.Sizeof(Style{}), unsafe.Sizeof(textStyle{}),
		unsafe.Sizeof(GlassSurface{}), unsafe.Sizeof(elemState{}),
		unsafe.Sizeof(DivEl{}), unsafe.Sizeof(TextEl{}))
	t.Logf("nodes=%d states=%d painted=%d monoY=%v heap_alloc_mb=%.2f",
		countNodes(root.mainTree), len(root.store.states), len(root.store.painted),
		root.mainTree.monotonicY, float64(ms.HeapAlloc)/(1024*1024))
}
