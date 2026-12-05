package el

// Element construction, like Render itself, is serialized by the UI frame
// lock. Scope the allocator to Render so ordinary elements constructed before
// opening a window and Context.Cache builders retain their own storage.
var buildingArena *nodeArena

const nodeChunkSize = 32

type nodeArena struct {
	chunks      []*[nodeChunkSize]Node
	used, dirty int
	owner       *arenaOwner
	divs        frameHandles[DivEl]
	texts       frameHandles[TextEl]
	inputs      frameHandles[InputEl]
	widgets     frameHandles[WidgetEl]
	styleExtras extraPool[styleExtra]
	nodeExtras  extraPool[nodeExtra]
}

// extraPool recycles cold per-node extension structs across build passes so
// nodes that never set rare modifiers pay zero memory, while warmed builds
// that do use them make zero per-node heap allocations.
type extraPool[T any] struct {
	chunks      []*[nodeChunkSize]T
	used, dirty int
}

func (p *extraPool[T]) begin() {
	p.dirty = max(p.dirty, p.used)
	p.used = 0
}

func (p *extraPool[T]) alloc() *T {
	chunk, slot := p.used/nodeChunkSize, p.used%nodeChunkSize
	if chunk == len(p.chunks) {
		p.chunks = append(p.chunks, new([nodeChunkSize]T))
	}
	v := &p.chunks[chunk][slot]
	p.used++
	var zero T
	*v = zero
	return v
}

func (p *extraPool[T]) finish() {
	keep := min(len(p.chunks), (p.used+nodeChunkSize-1)/nodeChunkSize+1)
	var zero T
	for i, end := p.used, max(p.dirty, p.used); i < end; i++ {
		p.chunks[i/nodeChunkSize][i%nodeChunkSize] = zero
	}
	clear(p.chunks[keep:])
	p.chunks = p.chunks[:keep]
	p.dirty = p.used
}

// Validation needs only a generation. This record has no back-pointer to the
// root or its chunks; node storage is owned separately by the arena.
type arenaOwner struct{ generation uint64 }

// Pointer builders need independent handles: reusing a handle would let an old
// pointer acquire the new generation. Batch their small allocations, but never
// reuse a batch in another build pass. Only the large nodes are recycled.
type frameHandles[T any] struct {
	batch      []T
	next, used int
	previous   int
}

func (h *frameHandles[T]) reset() {
	h.previous = h.used
	h.batch, h.next, h.used = nil, 0, 0
}

func (h *frameHandles[T]) alloc() *T {
	if h.next == len(h.batch) {
		// Bound retention by one 32-handle batch, but avoid reserving 32
		// wrappers for a root that only built a few of this kind last pass.
		h.batch = make([]T, min(nodeChunkSize, max(4, h.previous-h.used)))
		h.next = 0
	}
	v := &h.batch[h.next]
	h.next++
	h.used++
	return v
}

func (a *nodeArena) allocNodeExtra() *nodeExtra {
	chunk, slot := a.nodeExtras.used/nodeChunkSize, a.nodeExtras.used%nodeChunkSize
	if chunk == len(a.nodeExtras.chunks) {
		a.nodeExtras.chunks = append(a.nodeExtras.chunks, new([nodeChunkSize]nodeExtra))
	}
	v := &a.nodeExtras.chunks[chunk][slot]
	a.nodeExtras.used++
	positions, ranges := v.flowPositions[:0], v.textRanges[:0]
	*v = nodeExtra{flowPositions: positions, textRanges: ranges}
	return v
}

func (a *nodeArena) begin() {
	if a.owner == nil {
		a.owner = new(arenaOwner)
	}
	// Stop before wrapping: an old handle must never become valid again.
	if a.owner.generation == ^uint64(0) {
		panic("el: element arena generation exhausted")
	}
	a.owner.generation++
	a.dirty = max(a.dirty, a.used)
	a.used = 0
	a.divs.reset()
	a.texts.reset()
	a.inputs.reset()
	a.widgets.reset()
	a.styleExtras.begin()
	a.nodeExtras.begin()
}

func (a *nodeArena) alloc() *Node {
	if a.owner.generation == 1 {
		// A widget/token renderer may create a root for a single layout. Do
		// not give those short-lived roots a full chunk they will never reuse.
		return &Node{arena: a.owner, forceW: -1, forceH: -1}
	}
	chunk, slot := a.used/nodeChunkSize, a.used%nodeChunkSize
	if chunk == len(a.chunks) {
		a.chunks = append(a.chunks, new([nodeChunkSize]Node))
	}
	n := &a.chunks[chunk][slot]
	a.used++
	children := n.children[:0]
	clear(n.children)
	*n = Node{arena: a.owner, children: children, forceW: -1, forceH: -1}
	return n
}

// finish drops references from nodes omitted by this pass. One empty chunk
// absorbs small changes in visible row count; larger vanished trees are freed.
func (a *nodeArena) finish() {
	keep := min(len(a.chunks), (a.used+nodeChunkSize-1)/nodeChunkSize+1)
	// Unlike a value handle, a saved pointer builder can retain a dropped
	// chunk. Clear those nodes too, so it cannot keep callbacks or views alive.
	for i, end := a.used, max(a.dirty, a.used); i < end; i++ {
		a.chunks[i/nodeChunkSize][i%nodeChunkSize] = Node{}
	}
	clear(a.chunks[keep:])
	a.chunks = a.chunks[:keep]
	a.dirty = a.used
	a.styleExtras.finish()
	a.nodeExtras.finish()
}

func (a *nodeArena) pooled() bool { return a != nil && a.owner.generation > 1 }

func (s *Styled[T]) init(n *Node, self *T) {
	s.n, s.self = n, self
	if n.arena != nil {
		s.generation = n.arena.generation
	}
}

func (s *Styled[T]) node() *Node {
	n := s.n
	if s.generation != 0 && (n.arena == nil || n.arena.generation != s.generation) {
		panic("el: element used after its build pass; keep view state or use Context.Cache")
	}
	if n.arena != nil && buildingArena != nil && n.arena != buildingArena.owner {
		panic("el: element belongs to another root; build elements separately for each root")
	}
	return n
}

func checkElementOwner(parent, child *Node) {
	if parent.arena == nil && child.arena != nil {
		panic("el: a persistent element cannot retain a frame element; build the whole subtree inside Context.Cache")
	}
	if parent.arena != nil && child.arena != nil && child.arena != parent.arena {
		panic("el: element belongs to another root; build elements separately for each root")
	}
}
