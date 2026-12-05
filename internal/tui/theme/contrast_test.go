package theme

import (
	"image/color"
	"testing"
)

func TestContrastCalculationDarkAndLightThemes(t *testing.T) {
	// Dark theme with pastel blue accent (like screenshot 1)
	darkBg := color.NRGBA{R: 0x1c, G: 0x1c, B: 0x1c, A: 255}
	darkFg := color.NRGBA{R: 0xe5, G: 0xe5, B: 0xd8, A: 255}
	pastelBlue := color.NRGBA{R: 0x80, G: 0x9f, B: 0xb8, A: 255}

	got := BestContrastColor(pastelBlue, darkBg, darkFg)
	if got != darkBg {
		t.Fatalf("expected dark terminal bg %v for pastel blue, got %v", darkBg, got)
	}
	if ratio := ContrastRatio(pastelBlue, got); ratio < 4.5 {
		t.Fatalf("expected WCAG AA contrast >= 4.5, got %.2f", ratio)
	}

	// Light theme with dark slate blue accent (like screenshot 2)
	lightBg := color.NRGBA{R: 0xf0, G: 0xea, B: 0xb2, A: 255}
	lightFg := color.NRGBA{R: 0x3c, G: 0x38, B: 0x36, A: 255}
	slateBlue := color.NRGBA{R: 0x4c, G: 0x6b, B: 0x94, A: 255}

	gotLight := BestContrastColor(slateBlue, lightBg, lightFg)
	if ratio := ContrastRatio(slateBlue, gotLight); ratio < 4.5 {
		t.Fatalf("expected WCAG AA contrast >= 4.5 on light theme, got %.2f (picked %v)", ratio, gotLight)
	}
}

func TestParseOSC4Reply(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		wantIdx int
		wantCol color.NRGBA
		wantOK  bool
	}{
		{
			name:    "16-bit rgb BEL",
			raw:     "\x1b]4;4;rgb:8080/9f9f/b8b8\x07",
			wantIdx: 4,
			wantCol: color.NRGBA{R: 0x80, G: 0x9f, B: 0xb8, A: 255},
			wantOK:  true,
		},
		{
			name:    "8-bit rgb ST",
			raw:     "\x1b]4;6;rgb:7a/a8/9f\x1b\\",
			wantIdx: 6,
			wantCol: color.NRGBA{R: 0x7a, G: 0xa8, B: 0x9f, A: 255},
			wantOK:  true,
		},
		{
			name:    "hex color",
			raw:     "\x1b]4;4;#4c6b94\x07",
			wantIdx: 4,
			wantCol: color.NRGBA{R: 0x4c, G: 0x6b, B: 0x94, A: 255},
			wantOK:  true,
		},
		{
			name:   "unrelated osc",
			raw:    "\x1b]0;flashback\x07",
			wantOK: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			idx, col, ok := ParseOSC4Reply(tc.raw)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}
			if !ok {
				return
			}
			if idx != tc.wantIdx {
				t.Fatalf("idx = %d, want %d", idx, tc.wantIdx)
			}
			if col != tc.wantCol {
				t.Fatalf("col = %#v, want %#v", col, tc.wantCol)
			}
		})
	}
}
