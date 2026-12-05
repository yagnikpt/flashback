package theme

import (
	"image/color"
	"math"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
)

// RelativeLuminance computes WCAG 2.1 relative luminance in [0, 1].
func RelativeLuminance(c color.Color) float64 {
	if c == nil {
		return 0
	}
	r16, g16, b16, _ := c.RGBA()
	r := linearizeChannel(float64(r16) / 65535.0)
	g := linearizeChannel(float64(g16) / 65535.0)
	b := linearizeChannel(float64(b16) / 65535.0)
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func linearizeChannel(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

// ContrastRatio returns the WCAG 2.1 contrast ratio in [1, 21].
func ContrastRatio(a, b color.Color) float64 {
	la := RelativeLuminance(a)
	lb := RelativeLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// BestContrastColor picks the highest-contrast text color against bg.
// It prefers the terminal's own background or foreground colors when they
// meet WCAG AA (>= 4.5), falling back to black or white otherwise.
func BestContrastColor(bg, termBg, termFg color.Color) color.Color {
	if bg == nil {
		return nil
	}

	const minAA = 4.5
	var bestNative color.Color
	bestNativeRatio := 0.0
	for _, cand := range []color.Color{termBg, termFg} {
		if cand == nil {
			continue
		}
		if _, ok := cand.(lipgloss.NoColor); ok {
			continue
		}
		ratio := ContrastRatio(bg, cand)
		if ratio > bestNativeRatio {
			bestNativeRatio = ratio
			bestNative = cand
		}
	}
	if bestNative != nil && bestNativeRatio >= minAA {
		return bestNative
	}

	black := color.NRGBA{R: 0, G: 0, B: 0, A: 255}
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	best := bestNative
	bestRatio := bestNativeRatio
	for _, cand := range []color.Color{black, white} {
		ratio := ContrastRatio(bg, cand)
		if ratio > bestRatio {
			bestRatio = ratio
			best = cand
		}
	}
	return best
}

// ParseOSC4Reply parses an OSC 4 palette color query reply, such as:
// "\x1b]4;4;rgb:8080/9f9f/b8b8\x07" or "\x1b]4;4;#809fb8\x1b\\".
func ParseOSC4Reply(raw string) (int, color.Color, bool) {
	s := raw
	switch {
	case strings.HasPrefix(s, "\x1b]"):
		s = s[2:]
	case strings.HasPrefix(s, "\x9d"):
		s = s[1:]
	default:
		return 0, nil, false
	}

	s = strings.TrimSuffix(s, "\x07")
	s = strings.TrimSuffix(s, "\x1b\\")
	s = strings.TrimSuffix(s, "\x9c")

	parts := strings.SplitN(s, ";", 3)
	if len(parts) != 3 || parts[0] != "4" {
		return 0, nil, false
	}

	idx, err := strconv.Atoi(parts[1])
	if err != nil || idx < 0 {
		return 0, nil, false
	}

	col, ok := parseXColor(parts[2])
	if !ok {
		return 0, nil, false
	}
	return idx, col, true
}

func parseXColor(spec string) (color.Color, bool) {
	spec = strings.TrimSpace(spec)
	if strings.HasPrefix(spec, "rgb:") {
		channels := strings.Split(strings.TrimPrefix(spec, "rgb:"), "/")
		if len(channels) != 3 {
			return nil, false
		}
		r, ok1 := parseHexChannel(channels[0])
		g, ok2 := parseHexChannel(channels[1])
		b, ok3 := parseHexChannel(channels[2])
		if !ok1 || !ok2 || !ok3 {
			return nil, false
		}
		return color.NRGBA{R: r, G: g, B: b, A: 255}, true
	}

	if strings.HasPrefix(spec, "#") && len(spec) == 7 {
		v, err := strconv.ParseUint(spec[1:], 16, 32)
		if err != nil {
			return nil, false
		}
		return color.NRGBA{
			R: uint8((v >> 16) & 0xff),
			G: uint8((v >> 8) & 0xff),
			B: uint8(v & 0xff),
			A: 255,
		}, true
	}

	return nil, false
}

func parseHexChannel(h string) (uint8, bool) {
	if len(h) == 0 || len(h) > 4 {
		return 0, false
	}
	v, err := strconv.ParseUint(h, 16, 16)
	if err != nil {
		return 0, false
	}
	switch len(h) {
	case 1:
		return uint8(v * 0x11), true
	case 2:
		return uint8(v), true
	case 3:
		return uint8(v >> 4), true
	case 4:
		return uint8(v >> 8), true
	}
	return 0, false
}
