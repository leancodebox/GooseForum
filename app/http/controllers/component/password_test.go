package component

import "testing"

func BenchmarkValidatePassword(b *testing.B) {
	for b.Loop() {
		if err := ValidatePassword("Example-Password-2026!", 8); err != nil {
			b.Fatal(err)
		}
	}
}

func TestPasswordASCIIRequirements(t *testing.T) {
	for _, tc := range []struct {
		password string
		valid    bool
	}{
		{"1234567Z", true}, {"a1234567", true}, {"中文a1", true}, {"abcdefg１", false}, {"1234567Ａ", false}, {"a123456", false},
	} {
		if got := ValidatePassword(tc.password, 0) == nil; got != tc.valid {
			t.Errorf("%q valid=%v", tc.password, got)
		}
	}
}
