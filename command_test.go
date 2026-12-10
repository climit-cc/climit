package climit

import "testing"

func TestTUIShellQuote(t *testing.T) {
	if got := shellQuote("a'b"); got != "'a'\"'\"'b'" {
		t.Fatal(got)
	}
	for _, tc := range []struct{ value, want string }{
		{"", "''"},
		{"a b", "'a b'"},
		{"$(id)", "'$(id)'"},
		{"a;b", "'a;b'"},
		{"a\nb", "'a\nb'"},
		{"-E", "-E"},
	} {
		if got := shellQuote(tc.value); got != tc.want {
			t.Fatalf("quote %q: %q", tc.value, got)
		}
	}
}
