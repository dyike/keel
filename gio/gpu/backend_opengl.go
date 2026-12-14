// SPDX-License-Identifier: Unlicense OR MIT

//go:build !noopengl && ((!darwin && !ios) || nometal)

package gpu

// Keel patch: the existing noopengl option must exclude registration too;
// otherwise its init function retains the backend and native GL bindings.
// On darwin and ios, OpenGL contexts are only built under -tags nometal,
// so skip OpenGL registration on default Metal builds.
import _ "github.com/dyike/keel/gio/gpu/internal/opengl"
