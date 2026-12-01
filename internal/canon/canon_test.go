package canon

import "testing"

func TestNum(t *testing.T) {
	for in, want := range map[float64]string{12: "12", 12.000000001: "12", 0.5: "0.5", 1.255: "1.25", -0.001: "0"} {
		if got := Num(in); got != want {
			t.Errorf("Num(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestHex(t *testing.T) {
	cases := map[string]string{"0xFF1A2B3C": "#1A2B3CFF", "0x801A2B3C": "#1A2B3C80", "0x1A2B3C": "#1A2B3CFF", "0xFF1A2B3CL": "#1A2B3CFF"}
	for in, want := range cases {
		if got, ok := ARGBHex(in); !ok || got != want {
			t.Errorf("ARGBHex(%q) = %q %v", in, got, ok)
		}
	}
	css := map[string]string{"#1A2B3C": "#1A2B3CFF", "#801A2B3C": "#1A2B3C80", "#fff": "#FFFFFFFF", "#8fff": "#FFFFFF88"}
	for in, want := range css {
		if got, ok := CSSHex(in); !ok || got != want {
			t.Errorf("CSSHex(%q) = %q %v", in, got, ok)
		}
	}
	if _, ok := CSSHex("#zz"); ok {
		t.Error("CSSHex must reject non-hex")
	}
}

func TestType(t *testing.T) {
	s, w := 16.0, 600.0
	if got := Type(&s, nil, &w); got != "16/-/600" {
		t.Errorf("Type = %q", got)
	}
}
