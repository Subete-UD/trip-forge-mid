package domain

import (
	"strings"
	"testing"
)

func TestIDConductorValido(t *testing.T) {
	casos := []struct {
		id     string
		valido bool
	}{
		{"usr-12", true},
		{"usr_12", true},
		{"USR12", true},
		{strings.Repeat("a", 128), true},
		{strings.Repeat("a", 129), false},
		{"", false},
		{"usr.01", false},
		{"usr 01", false},
		{"usr/01", false},
		{"usr%2F01", false},
		{"..", false},
		{"usr-01\n", false},
	}
	for _, c := range casos {
		if got := IDConductorValido(c.id); got != c.valido {
			t.Errorf("IDConductorValido(%q) = %v, se esperaba %v", c.id, got, c.valido)
		}
	}
}
