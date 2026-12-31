// SPDX-License-Identifier: Unlicense OR MIT

package app

import (
	"errors"
	"strings"
	"sync"
	"sync/atomic"
)

// AndroidFilePickerMode selects the Android picker intent strategy.
type AndroidFilePickerMode int

const (
	AndroidFilePickerFiles AndroidFilePickerMode = iota
	AndroidFilePickerImages
	AndroidFilePickerVideos
	AndroidFilePickerImagesAndVideos
)

// AndroidFilePickerRequest configures a native Android file or media picker.
type AndroidFilePickerRequest struct {
	Mode      AndroidFilePickerMode
	Multiple  bool
	MIMETypes []string
}

type androidFilePickerSession struct {
	paths []string
	done  func([]string, error)
}

type androidFilePickerRegistry struct {
	seq      atomic.Int64
	mu       sync.Mutex
	sessions map[int64]*androidFilePickerSession
}

func (r *androidFilePickerRegistry) start(done func([]string, error)) int64 {
	id := r.seq.Add(1)
	r.mu.Lock()
	if r.sessions == nil {
		r.sessions = make(map[int64]*androidFilePickerSession)
	}
	r.sessions[id] = &androidFilePickerSession{done: done}
	r.mu.Unlock()
	return id
}

func (r *androidFilePickerRegistry) appendPath(id int64, path string) {
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	r.mu.Lock()
	if s := r.sessions[id]; s != nil {
		s.paths = append(s.paths, path)
	}
	r.mu.Unlock()
}

func (r *androidFilePickerRegistry) finish(id int64, errMsg string) {
	var err error
	if msg := strings.TrimSpace(errMsg); msg != "" {
		err = errors.New("app: android file picker: " + msg)
	}
	r.complete(id, err)
}

func (r *androidFilePickerRegistry) fail(id int64, err error) {
	if err == nil {
		err = errors.New("app: android file picker failed")
	}
	r.complete(id, err)
}

func (r *androidFilePickerRegistry) complete(id int64, err error) {
	r.mu.Lock()
	s := r.sessions[id]
	delete(r.sessions, id)
	r.mu.Unlock()
	if s == nil || s.done == nil {
		return
	}
	paths := s.paths
	if len(paths) > 0 {
		err = nil
	}
	go s.done(paths, err)
}

func joinAndroidPickerMIMETypes(mimes []string) string {
	var clean []string
	for _, m := range mimes {
		if s := strings.TrimSpace(m); s != "" {
			clean = append(clean, s)
		}
	}
	return strings.Join(clean, "\n")
}
