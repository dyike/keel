// SPDX-License-Identifier: Unlicense OR MIT

package app

import "sync"

// androidMainQueue serializes closures dispatched to the Android main Looper in
// strict FIFO order and coalesces redundant wakeup notifications until a drain
// pass starts.
type androidMainQueue[T any] struct {
	mu        sync.Mutex
	funcs     []func(T)
	scheduled bool
	wake      func()
}

func (q *androidMainQueue[T]) enqueue(f func(T)) {
	if f == nil {
		return
	}
	q.mu.Lock()
	q.funcs = append(q.funcs, f)
	needWake := !q.scheduled
	if needWake && q.wake != nil {
		q.scheduled = true
	}
	wake := q.wake
	q.mu.Unlock()
	if needWake && wake != nil {
		wake()
	}
}

// drain takes the queued FIFO batch and runs each function via run. Clearing
// scheduled before invoking callbacks ensures re-entrant enqueues schedule a
// follow-up Looper wakeup without starving Android's main Looper.
func (q *androidMainQueue[T]) drain(run func(func(T))) {
	q.mu.Lock()
	batch := q.funcs
	q.funcs = nil
	q.scheduled = false
	q.mu.Unlock()
	for i, f := range batch {
		batch[i] = nil
		run(f)
	}
}

// androidClipboardJNI abstracts Android clipboard JNI calls so local-reference
// cleanup and fallback context selection can be tested on any host OS.
type androidClipboardJNI[Obj any] struct {
	hasView    func() bool
	getContext func() (Obj, error)
	appContext func() Obj
	isZero     func(Obj) bool
	newString  func(string) (Obj, error)
	goString   func(Obj) string
	write      func(ctx, str Obj) error
	read       func(ctx Obj) (Obj, error)
	deleteRef  func(Obj)
}

func resolveAndroidClipboardContext[Obj any](ops androidClipboardJNI[Obj]) (ctx Obj, local bool) {
	if ops.hasView != nil && ops.hasView() && ops.getContext != nil {
		c, err := ops.getContext()
		if err == nil && !ops.isZero(c) {
			return c, true
		}
		if !ops.isZero(c) && ops.deleteRef != nil {
			ops.deleteRef(c)
		}
	}
	if ops.appContext != nil {
		return ops.appContext(), false
	}
	var zero Obj
	return zero, false
}

func androidWriteClipboard[Obj any](ops androidClipboardJNI[Obj], text string) error {
	ctx, localCtx := resolveAndroidClipboardContext(ops)
	if ops.isZero(ctx) {
		return nil
	}
	if localCtx && ops.deleteRef != nil {
		defer ops.deleteRef(ctx)
	}
	jstr, err := ops.newString(text)
	if err != nil || ops.isZero(jstr) {
		if !ops.isZero(jstr) && ops.deleteRef != nil {
			ops.deleteRef(jstr)
		}
		return err
	}
	if ops.deleteRef != nil {
		defer ops.deleteRef(jstr)
	}
	return ops.write(ctx, jstr)
}

func androidReadClipboard[Obj any](ops androidClipboardJNI[Obj]) (string, bool) {
	ctx, localCtx := resolveAndroidClipboardContext(ops)
	if ops.isZero(ctx) {
		return "", false
	}
	res, err := ops.read(ctx)
	if localCtx && ops.deleteRef != nil {
		ops.deleteRef(ctx)
	}
	if err != nil {
		if !ops.isZero(res) && ops.deleteRef != nil {
			ops.deleteRef(res)
		}
		return "", false
	}
	if ops.isZero(res) {
		return "", true
	}
	content := ops.goString(res)
	if ops.deleteRef != nil {
		ops.deleteRef(res)
	}
	return content, true
}
