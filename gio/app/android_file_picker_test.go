// SPDX-License-Identifier: Unlicense OR MIT

package app

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestAndroidFilePickerRegistryMultiSelectAndDuplicateFinish(t *testing.T) {
	var reg androidFilePickerRegistry
	doneCh := make(chan struct {
		paths []string
		err   error
	}, 2)

	id := reg.start(func(paths []string, err error) {
		doneCh <- struct {
			paths []string
			err   error
		}{paths: paths, err: err}
	})

	reg.appendPath(id, "/cache/keel-photo-1.jpg")
	reg.appendPath(id, "   ")
	reg.appendPath(id, "/cache/keel-photo-2.mp4")
	reg.finish(id, "partial_error_ignored_when_paths_present")
	reg.finish(id, "duplicate_ignored")

	select {
	case res := <-doneCh:
		if res.err != nil {
			t.Fatalf("unexpected error: %v", res.err)
		}
		want := []string{"/cache/keel-photo-1.jpg", "/cache/keel-photo-2.mp4"}
		if !reflect.DeepEqual(res.paths, want) {
			t.Fatalf("paths = %v, want %v", res.paths, want)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for picker completion")
	}

	select {
	case extra := <-doneCh:
		t.Fatalf("unexpected duplicate callback: %+v", extra)
	case <-time.After(20 * time.Millisecond):
	}
}

func TestAndroidFilePickerRegistryCancelAndError(t *testing.T) {
	var reg androidFilePickerRegistry

	cancelCh := make(chan error, 1)
	cancelID := reg.start(func(paths []string, err error) {
		if len(paths) != 0 {
			t.Errorf("expected empty paths on cancel, got %v", paths)
		}
		cancelCh <- err
	})
	reg.finish(cancelID, "")
	select {
	case err := <-cancelCh:
		if err != nil {
			t.Fatalf("cancel error = %v, want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for cancel")
	}

	errCh := make(chan error, 1)
	errID := reg.start(func(paths []string, err error) {
		errCh <- err
	})
	reg.fail(errID, errors.New("boom"))
	select {
	case err := <-errCh:
		if err == nil || err.Error() != "boom" {
			t.Fatalf("fail error = %v, want boom", err)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for fail")
	}
}

func TestJoinAndroidPickerMIMETypes(t *testing.T) {
	got := joinAndroidPickerMIMETypes([]string{" image/png ", "", "video/mp4", "  "})
	if got != "image/png\nvideo/mp4" {
		t.Fatalf("joinAndroidPickerMIMETypes = %q, want %q", got, "image/png\nvideo/mp4")
	}
}
