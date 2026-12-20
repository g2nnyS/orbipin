package store

import (
	"strings"
	"testing"
)

func TestVaultScope(t *testing.T) {
	if _, err := NewVault(nil); err == nil {
		t.Fatal("no key")
	}
	v, err := NewVault(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	x := v.seal("accountA", "api", "value123")
	if x == v.seal("accountA", "api", "value123") || strings.Contains(x, "value123") {
		t.Fatal("expected new encrypted data")
	}
	if got, err := v.open("accountA", "api", x); err != nil || got != "value123" {
		t.Fatal(err)
	}
	for _, args := range [][3]string{{"accountA", "other", x}, {"accountB", "api", x}, {"accountA", "api", "plaintext"}, {"accountA", "api", x[:len(x)-2]}} {
		if _, err := v.open(args[0], args[1], args[2]); err == nil {
			t.Fatal("unbound or corrupt secret accepted")
		}
	}
}
