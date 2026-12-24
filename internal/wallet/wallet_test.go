package wallet

import (
	"strings"
	"testing"
)

func TestLabel(t *testing.T) {
	name := strings.Repeat("Я", 40)
	if got, err := Label(" " + name + " "); err != nil || got != name {
		t.Fatal("valid label rejected")
	}
	for _, s := range []string{" ", name + "a", "a\nb", "a\u202eb", "a\x00b", "\xff"} {
		if _, err := Label(s); err != ErrLabel {
			t.Errorf("accepted %q", s)
		}
	}
}
