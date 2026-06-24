package sourcemaps

import "errors"

// Base64 VLQ decoding for Source Map v3 "mappings". Each VLQ value is a sequence
// of base64 digits; the lowest bit of the first digit is the sign, and the
// continuation bit (0x20) marks whether more digits follow.

const (
	vlqBaseShift = 5
	vlqBase      = 1 << vlqBaseShift // 32
	vlqBaseMask  = vlqBase - 1       // 31
	vlqContinue  = vlqBase           // 32
)

var b64Table [256]int

func init() {
	const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	for i := range b64Table {
		b64Table[i] = -1
	}
	for i := 0; i < len(chars); i++ {
		b64Table[chars[i]] = i
	}
}

// decodeVLQ reads one signed VLQ value from s starting at pos, returning the
// value and the next position.
func decodeVLQ(s string, pos int) (value, next int, err error) {
	result := 0
	shift := 0
	for {
		if pos >= len(s) {
			return 0, pos, errors.New("sourcemap: truncated VLQ")
		}
		digit := b64Table[s[pos]]
		if digit < 0 {
			return 0, pos, errors.New("sourcemap: invalid base64 digit")
		}
		pos++
		result += (digit & vlqBaseMask) << shift
		if digit&vlqContinue == 0 {
			break
		}
		shift += vlqBaseShift
	}
	// The least-significant bit is the sign.
	negate := result&1 == 1
	result >>= 1
	if negate {
		result = -result
	}
	return result, pos, nil
}

// encodeVLQ appends the base64-VLQ encoding of value to dst. Used by tests to
// build fixtures, kept here so encode/decode stay in lockstep.
func encodeVLQ(dst []byte, value int) []byte {
	const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	var v int
	if value < 0 {
		v = ((-value) << 1) | 1
	} else {
		v = value << 1
	}
	for {
		digit := v & vlqBaseMask
		v >>= vlqBaseShift
		if v > 0 {
			digit |= vlqContinue
		}
		dst = append(dst, chars[digit])
		if v == 0 {
			break
		}
	}
	return dst
}
