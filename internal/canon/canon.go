// Package canon formats design values the same way on the Figma side and the
// code side, so that comparing them is plain string equality.
package canon

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Num formats a length (px = dp = pt at 1x) rounded to 0.01 without trailing
// zeros. The rounding removes float noise (12.000000001) and nothing more.
func Num(v float64) string {
	r := math.Round(v*100) / 100
	s := strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", r), "0"), ".")
	if s == "-0" {
		return "0"
	}
	return s
}

// RGBA formats channels in 0..1 as #RRGGBBAA.
func RGBA(r, g, b, a float64) string {
	return fmt.Sprintf("#%02X%02X%02X%02X", channel(r), channel(g), channel(b), channel(a))
}

func channel(v float64) int {
	c := int(math.Round(v * 255))
	return max(0, min(255, c))
}

// ARGBHex converts a 0xAARRGGBB literal (Compose Color(0x...)) to #RRGGBBAA.
// A 6-digit literal has no alpha channel, so it is opaque.
func ARGBHex(lit string) (string, bool) {
	h := strings.TrimSuffix(strings.TrimSuffix(strings.ToUpper(strings.TrimPrefix(strings.TrimPrefix(lit, "0x"), "0X")), "U"), "L")
	switch len(h) {
	case 8:
		return "#" + h[2:] + h[:2], isHex(h)
	case 6:
		return "#" + h + "FF", isHex(h)
	}
	return "", false
}

// CSSHex converts #RGB, #ARGB, #RRGGBB or #AARRGGBB (Android resource order:
// alpha first) to #RRGGBBAA.
func CSSHex(s string) (string, bool) {
	h := strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(s), "#"))
	if !isHex(h) {
		return "", false
	}
	expand := func(x string) string {
		var b strings.Builder
		for _, c := range x {
			b.WriteRune(c)
			b.WriteRune(c)
		}
		return b.String()
	}
	switch len(h) {
	case 3:
		return "#" + expand(h) + "FF", true
	case 4:
		e := expand(h)
		return "#" + e[2:] + e[:2], true
	case 6:
		return "#" + h + "FF", true
	case 8:
		return "#" + h[2:] + h[:2], true
	}
	return "", false
}

// Type formats a text style as size/lineHeight/weight; an unknown part is "-".
func Type(size, lineHeight, weight *float64) string {
	part := func(v *float64) string {
		if v == nil {
			return "-"
		}
		return Num(*v)
	}
	return part(size) + "/" + part(lineHeight) + "/" + part(weight)
}

// ParseNumber parses a numeric literal, ignoring a trailing f/F/d/D suffix.
func ParseNumber(lit string) (float64, bool) {
	lit = strings.TrimRight(lit, "fFdD")
	v, err := strconv.ParseFloat(lit, 64)
	return v, err == nil
}

func isHex(s string) bool {
	for _, c := range s {
		if !strings.ContainsRune("0123456789ABCDEF", c) {
			return false
		}
	}
	return s != ""
}
