// Package rank generates fractional order keys: strings that sort in
// byte order, where a new key can always be made between any two others.
// Reordering a list then rewrites one key instead of renumbering the list
// (ADR-0003).
//
// A key is an integer part followed by a fraction. The first character
// of the integer part gives its length ('a' = 2, 'b' = 3, …, 'z' = 27 for
// positive integers; 'Z' = 2, 'Y' = 3, …, 'A' = 27 for negative ones), so
// appending to either end increments or decrements the integer and keys
// grow only with the logarithm of the list length. Only inserting again
// and again at the same spot grows the fraction, by about one character
// per six inserts.
//
// Digits are base 62 in ASCII order, so Go string comparison and
// MongoDB's binary string comparison agree with the intended order. A
// fraction never ends in the zero digit, which keeps room between any two
// keys.
package rank

import (
	"errors"
	"fmt"
	"strings"
)

const digits = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// The lowest and highest digits.
const (
	zero byte = '0'
	last byte = 'z'
)

// smallestInteger is the lowest integer part. It has no predecessor, so it
// is not a valid key by itself.
var smallestInteger = "A" + strings.Repeat(string(zero), 26)

// ErrInvalid reports a malformed key or bounds out of order.
var ErrInvalid = errors.New("invalid rank")

// Between returns a key that sorts strictly after a and strictly before
// b. An empty a means the start of the list and an empty b its end, so
// Between("", "") is the first key of an empty list.
func Between(a, b string) (string, error) {
	if a != "" {
		if err := Validate(a); err != nil {
			return "", err
		}
	}
	if b != "" {
		if err := Validate(b); err != nil {
			return "", err
		}
	}
	if a != "" && b != "" && a >= b {
		return "", fmt.Errorf("%w: %q is not before %q", ErrInvalid, a, b)
	}

	switch {
	case a == "" && b == "":
		return "a" + string(zero), nil

	case a == "":
		ib, _ := integerPart(b)
		fb := b[len(ib):]
		if ib == smallestInteger {
			return ib + midpoint("", fb, true), nil
		}
		if ib < b {
			return ib, nil
		}
		res, ok := decrement(ib)
		if !ok {
			return "", fmt.Errorf("%w: no key fits before %q", ErrInvalid, b)
		}
		if res == smallestInteger {
			// Reserved, so it needs a fraction to be a key.
			return res + midpoint("", "", false), nil
		}
		return res, nil

	case b == "":
		ia, _ := integerPart(a)
		fa := a[len(ia):]
		if i, ok := increment(ia); ok {
			return i, nil
		}
		return ia + midpoint(fa, "", false), nil
	}

	ia, _ := integerPart(a)
	fa := a[len(ia):]
	ib, _ := integerPart(b)
	fb := b[len(ib):]
	if ia == ib {
		return ia + midpoint(fa, fb, true), nil
	}
	i, ok := increment(ia)
	if !ok {
		return "", fmt.Errorf("%w: no key fits after %q", ErrInvalid, a)
	}
	if i < b {
		return i, nil
	}
	return ia + midpoint(fa, "", false), nil
}

// Validate reports whether key is a well-formed key.
func Validate(key string) error {
	if key == smallestInteger {
		return fmt.Errorf("%w: %q is reserved", ErrInvalid, key)
	}
	i, err := integerPart(key)
	if err != nil {
		return err
	}
	for k := 1; k < len(key); k++ {
		if strings.IndexByte(digits, key[k]) < 0 {
			return fmt.Errorf("%w: %q has a character outside base 62", ErrInvalid, key)
		}
	}
	if len(key) > len(i) && key[len(key)-1] == zero {
		return fmt.Errorf("%w: %q ends in a zero digit", ErrInvalid, key)
	}
	return nil
}

// midpoint returns a fraction between fractions a and b, where a < b. With
// hasB false, b is the end of the range. Neither may end in zero.
func midpoint(a, b string, hasB bool) string {
	if hasB {
		// Copy the common prefix, treating a as padded with zeros.
		n := 0
		for n < len(b) && digitAt(a, n) == b[n] {
			n++
		}
		if n > 0 {
			return b[:n] + midpoint(tail(a, n), b[n:], true)
		}
	}

	da := 0
	if a != "" {
		da = strings.IndexByte(digits, a[0])
	}
	db := len(digits)
	if hasB {
		db = strings.IndexByte(digits, b[0])
	}
	if db-da > 1 {
		return string(digits[(da+db+1)/2])
	}
	// The first digits are adjacent.
	if hasB && len(b) > 1 {
		return b[:1]
	}
	return string(digits[da]) + midpoint(tail(a, 1), "", false)
}

func digitAt(s string, i int) byte {
	if i < len(s) {
		return s[i]
	}
	return zero
}

func tail(s string, n int) string {
	if n >= len(s) {
		return ""
	}
	return s[n:]
}

// integerLength returns the length of an integer part from its head.
func integerLength(head byte) (int, error) {
	switch {
	case head >= 'a' && head <= 'z':
		return int(head-'a') + 2, nil
	case head >= 'A' && head <= 'Z':
		return int('Z'-head) + 2, nil
	}
	return 0, fmt.Errorf("%w: head %q", ErrInvalid, head)
}

func integerPart(key string) (string, error) {
	if key == "" {
		return "", fmt.Errorf("%w: empty key", ErrInvalid)
	}
	n, err := integerLength(key[0])
	if err != nil {
		return "", err
	}
	if n > len(key) {
		return "", fmt.Errorf("%w: %q is shorter than its integer part", ErrInvalid, key)
	}
	return key[:n], nil
}

// increment returns the next integer part, or false past the largest one.
func increment(x string) (string, bool) {
	head, digs := x[0], []byte(x[1:])
	for i := len(digs) - 1; i >= 0; i-- {
		d := strings.IndexByte(digits, digs[i]) + 1
		if d < len(digits) {
			digs[i] = digits[d]
			return string(head) + string(digs), true
		}
		digs[i] = zero
	}
	// Carried out of every digit: move to the next length.
	switch head {
	case 'Z':
		return "a" + string(zero), true
	case 'z':
		return "", false
	}
	head++
	if head > 'a' {
		digs = append(digs, zero)
	} else {
		digs = digs[:len(digs)-1]
	}
	return string(head) + string(digs), true
}

// decrement returns the previous integer part, or false below the smallest
// one.
func decrement(x string) (string, bool) {
	head, digs := x[0], []byte(x[1:])
	for i := len(digs) - 1; i >= 0; i-- {
		d := strings.IndexByte(digits, digs[i]) - 1
		if d >= 0 {
			digs[i] = digits[d]
			return string(head) + string(digs), true
		}
		digs[i] = last
	}
	// Borrowed out of every digit: move to the next length.
	switch head {
	case 'a':
		return "Z" + string(last), true
	case 'A':
		return "", false
	}
	head--
	if head < 'Z' {
		digs = append(digs, last)
	} else {
		digs = digs[:len(digs)-1]
	}
	return string(head) + string(digs), true
}
