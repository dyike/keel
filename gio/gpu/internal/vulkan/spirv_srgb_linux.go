// SPDX-License-Identifier: Unlicense OR MIT

//go:build linux && !android && !novulkan

package vulkan

import (
	"encoding/binary"
	"math"
)

// SPIR-V opcodes and GLSL.std.450 extended instruction numbers.
const (
	spvMagic                 uint32 = 0x07230203
	spvOpExtInstImport       uint32 = 11
	spvOpExtInst             uint32 = 12
	spvOpTypeBool            uint32 = 20
	spvOpTypeFloat           uint32 = 22
	spvOpTypeVector          uint32 = 23
	spvOpConstant            uint32 = 43
	spvOpConstantComposite   uint32 = 44
	spvOpFunction            uint32 = 54
	spvOpVectorShuffle       uint32 = 79
	spvOpImageSampleImplicit uint32 = 87
	spvOpFAdd                uint32 = 129
	spvOpFDiv                uint32 = 136
	spvOpSelect              uint32 = 169
	spvOpFOrdGreaterThan     uint32 = 186
	glslStd450Pow            uint32 = 26
	glslStd450FClamp         uint32 = 43
)

func spvInst(op uint32, args ...uint32) []uint32 {
	out := make([]uint32, 1+len(args))
	out[0] = (uint32(len(out)) << 16) | (op & 0xffff)
	copy(out[1:], args)
	return out
}

func spvStringWords(s string) []uint32 {
	b := append([]byte(s), 0)
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	words := make([]uint32, len(b)/4)
	for i := range words {
		words[i] = binary.LittleEndian.Uint32(b[i*4:])
	}
	return words
}

func spvDecodeString(words []uint32) string {
	b := make([]byte, len(words)*4)
	for i, w := range words {
		binary.LittleEndian.PutUint32(b[i*4:], w)
	}
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

// patchSPIRVSampleSRGB rewrites a SPIR-V fragment shader so every vec4
// OpImageSampleImplicitLod result has its RGB channels decoded from sRGB to
// linear, matching the hardware sRGB decode of ordinary RGBA textures.
// External YCbCr samplers output non-linear RGB; decoding here keeps Gio's
// linear-space blending, clipping and opacity passes visually accurate.
func patchSPIRVSampleSRGB(src []byte) ([]byte, bool) {
	if len(src) < 20 || len(src)%4 != 0 {
		return nil, false
	}
	words := make([]uint32, len(src)/4)
	for i := range words {
		words[i] = binary.LittleEndian.Uint32(src[i*4:])
	}
	if words[0] != spvMagic {
		return nil, false
	}
	bound := words[3]
	allocID := func() uint32 {
		id := bound
		bound++
		return id
	}

	var (
		glslID       uint32
		boolID       uint32
		f32ID        uint32
		v3fID        uint32
		v4fID        uint32
		v3bID        uint32
		firstFuncPos = -1
		extInsertPos = 5
		hasSample    bool
	)

	// Pass 1: inspect existing declarations and locate injection points.
	for i := 5; i < len(words); {
		wc := int(words[i] >> 16)
		op := words[i] & 0xffff
		if wc <= 0 || i+wc > len(words) {
			return nil, false
		}
		switch op {
		case 17, 10: // OpCapability, OpExtension
			extInsertPos = i + wc
		case spvOpExtInstImport:
			if wc >= 3 && spvDecodeString(words[i+2:i+wc]) == "GLSL.std.450" {
				glslID = words[i+1]
			}
			extInsertPos = i + wc
		case spvOpTypeBool:
			if wc == 2 && boolID == 0 {
				boolID = words[i+1]
			}
		case spvOpTypeFloat:
			if wc == 3 && words[i+2] == 32 && f32ID == 0 {
				f32ID = words[i+1]
			}
		case spvOpTypeVector:
			if wc == 4 {
				if words[i+2] == f32ID && words[i+3] == 3 && v3fID == 0 {
					v3fID = words[i+1]
				} else if words[i+2] == f32ID && words[i+3] == 4 && v4fID == 0 {
					v4fID = words[i+1]
				} else if boolID != 0 && words[i+2] == boolID && words[i+3] == 3 && v3bID == 0 {
					v3bID = words[i+1]
				}
			}
		case spvOpFunction:
			if firstFuncPos < 0 {
				firstFuncPos = i
			}
		case spvOpImageSampleImplicit:
			if wc >= 5 && v4fID != 0 && words[i+1] == v4fID {
				hasSample = true
			}
		}
		i += wc
	}
	if !hasSample || f32ID == 0 || v4fID == 0 || firstFuncPos < 0 {
		return nil, false
	}

	var extInst []uint32
	if glslID == 0 {
		glslID = allocID()
		args := append([]uint32{glslID}, spvStringWords("GLSL.std.450")...)
		extInst = spvInst(spvOpExtInstImport, args...)
	}

	// Build missing types and sRGB constants to insert right before first OpFunction.
	var decls []uint32
	if boolID == 0 {
		boolID = allocID()
		decls = append(decls, spvInst(spvOpTypeBool, boolID)...)
	}
	if v3fID == 0 {
		v3fID = allocID()
		decls = append(decls, spvInst(spvOpTypeVector, v3fID, f32ID, 3)...)
	}
	if v3bID == 0 {
		v3bID = allocID()
		decls = append(decls, spvInst(spvOpTypeVector, v3bID, boolID, 3)...)
	}
	constVec3 := func(val float32) uint32 {
		c := allocID()
		decls = append(decls, spvInst(spvOpConstant, f32ID, c, math.Float32bits(val))...)
		v := allocID()
		decls = append(decls, spvInst(spvOpConstantComposite, v3fID, v, c, c, c)...)
		return v
	}
	vZero := constVec3(0.0)
	vOne := constVec3(1.0)
	vThresh := constVec3(0.04045)
	vDiv1292 := constVec3(12.92)
	vAdd055 := constVec3(0.055)
	vDiv1055 := constVec3(1.055)
	vPow24 := constVec3(2.4)

	// Pass 2: emit patched SPIR-V stream.
	out := make([]uint32, 0, len(words)+len(extInst)+len(decls)+64)
	out = append(out, words[:5]...)
	for i := 5; i < len(words); {
		if len(extInst) > 0 && i == extInsertPos {
			out = append(out, extInst...)
			extInst = nil
		}
		if i == firstFuncPos {
			out = append(out, decls...)
		}
		wc := int(words[i] >> 16)
		op := words[i] & 0xffff
		if op == spvOpImageSampleImplicit && wc >= 5 && words[i+1] == v4fID {
			origRes := words[i+2]
			rawRes := allocID()
			// Emit the original sample into rawRes so origRes receives the linear vec4.
			sample := make([]uint32, wc)
			copy(sample, words[i:i+wc])
			sample[2] = rawRes
			out = append(out, sample...)

			rgb := allocID()
			s := allocID()
			lo := allocID()
			hiAdd := allocID()
			hiDiv := allocID()
			hi := allocID()
			cond := allocID()
			lin := allocID()

			out = append(out, spvInst(spvOpVectorShuffle, v3fID, rgb, rawRes, rawRes, 0, 1, 2)...)
			out = append(out, spvInst(spvOpExtInst, v3fID, s, glslID, glslStd450FClamp, rgb, vZero, vOne)...)
			out = append(out, spvInst(spvOpFDiv, v3fID, lo, s, vDiv1292)...)
			out = append(out, spvInst(spvOpFAdd, v3fID, hiAdd, s, vAdd055)...)
			out = append(out, spvInst(spvOpFDiv, v3fID, hiDiv, hiAdd, vDiv1055)...)
			out = append(out, spvInst(spvOpExtInst, v3fID, hi, glslID, glslStd450Pow, hiDiv, vPow24)...)
			out = append(out, spvInst(spvOpFOrdGreaterThan, v3bID, cond, s, vThresh)...)
			out = append(out, spvInst(spvOpSelect, v3fID, lin, cond, hi, lo)...)
			out = append(out, spvInst(spvOpVectorShuffle, v4fID, origRes, lin, rawRes, 0, 1, 2, 6)...)
		} else {
			out = append(out, words[i:i+wc]...)
		}
		i += wc
	}
	out[3] = bound

	res := make([]byte, len(out)*4)
	for i, w := range out {
		binary.LittleEndian.PutUint32(res[i*4:], w)
	}
	return res, true
}
