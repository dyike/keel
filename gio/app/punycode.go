// SPDX-License-Identifier: Unlicense OR MIT

package app

import (
	"errors"
	"math"
	"strings"
	"unicode/utf8"
)

// Keel patch: RFC 3492 Punycode decoding for URLEvent hosts without importing
// golang.org/x/net/idna (which pulls in large Unicode normalization and IDNA
// tables into every binary).

const (
	punyBase        = 36
	punyTMin        = 1
	punyTMax        = 26
	punySkew        = 38
	punyDamp        = 700
	punyInitialBias = 72
	punyInitialN    = 0x80
)

var errInvalidPunycode = errors.New("app: invalid punycode")

func punycodeToUnicode(host string) (string, error) {
	if !strings.Contains(strings.ToLower(host), "xn--") {
		return host, nil
	}
	labels := strings.Split(host, ".")
	for i, label := range labels {
		if len(label) >= 4 && strings.EqualFold(label[:4], "xn--") {
			decoded, err := decodePunycodeLabel(label[4:])
			if err != nil {
				return "", err
			}
			labels[i] = decoded
		}
	}
	return strings.Join(labels, "."), nil
}

func decodePunycodeLabel(encoded string) (string, error) {
	n := int32(punyInitialN)
	i := int32(0)
	bias := int32(punyInitialBias)

	var out []rune
	pos := strings.LastIndexByte(encoded, '-')
	if pos >= 0 {
		for j := 0; j < pos; j++ {
			b := encoded[j]
			if b >= 0x80 {
				return "", errInvalidPunycode
			}
			out = append(out, rune(b))
		}
		encoded = encoded[pos+1:]
	}

	for len(encoded) > 0 {
		oldi := i
		w := int32(1)
		for k := int32(punyBase); ; k += punyBase {
			if len(encoded) == 0 {
				return "", errInvalidPunycode
			}
			digit, ok := punycodeDigit(encoded[0])
			if !ok {
				return "", errInvalidPunycode
			}
			encoded = encoded[1:]
			if digit > (math.MaxInt32-i)/w {
				return "", errInvalidPunycode
			}
			i += digit * w
			t := k - bias
			if t < punyTMin {
				t = punyTMin
			} else if t > punyTMax {
				t = punyTMax
			}
			if digit < t {
				break
			}
			if w > math.MaxInt32/(punyBase-t) {
				return "", errInvalidPunycode
			}
			w *= punyBase - t
		}
		outLen := int32(len(out)) + 1
		bias = punycodeAdapt(i-oldi, outLen, oldi == 0)
		if i/outLen > math.MaxInt32-n {
			return "", errInvalidPunycode
		}
		n += i / outLen
		i %= outLen
		if !utf8.ValidRune(rune(n)) || n < punyInitialN {
			return "", errInvalidPunycode
		}
		out = append(out, 0)
		copy(out[i+1:], out[i:])
		out[i] = rune(n)
		i++
	}
	return string(out), nil
}

func punycodeDigit(b byte) (int32, bool) {
	switch {
	case 'a' <= b && b <= 'z':
		return int32(b - 'a'), true
	case 'A' <= b && b <= 'Z':
		return int32(b - 'A'), true
	case '0' <= b && b <= '9':
		return int32(b - '0' + 26), true
	default:
		return 0, false
	}
}

func punycodeAdapt(delta, numPoints int32, firstTime bool) int32 {
	if firstTime {
		delta /= punyDamp
	} else {
		delta /= 2
	}
	delta += delta / numPoints
	k := int32(0)
	for delta > ((punyBase-punyTMin)*punyTMax)/2 {
		delta /= punyBase - punyTMin
		k += punyBase
	}
	return k + ((punyBase-punyTMin+1)*delta)/(delta+punySkew)
}
