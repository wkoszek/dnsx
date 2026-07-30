package main

import (
	"reflect"
	"testing"
)

// splitArgs decides whether --dry-run is honored, so a bug here is the
// difference between inspecting a DS record and publishing one.
func TestSplitArgs(t *testing.T) {
	valueFlags := map[string]bool{"registrar": true, "delete": true}

	cases := []struct {
		name           string
		argv           []string
		wantFlags      []string
		wantPositional []string
	}{
		{
			name:           "flag after positional is still a flag",
			argv:           []string{"koszek.com", "--dry-run"},
			wantFlags:      []string{"--dry-run"},
			wantPositional: []string{"koszek.com"},
		},
		{
			name:           "flag before positional",
			argv:           []string{"--dry-run", "koszek.com"},
			wantFlags:      []string{"--dry-run"},
			wantPositional: []string{"koszek.com"},
		},
		{
			name:           "value flag consumes its argument",
			argv:           []string{"koszek.com", "--registrar", "porkbun"},
			wantFlags:      []string{"--registrar", "porkbun"},
			wantPositional: []string{"koszek.com"},
		},
		{
			name:           "equals form does not consume next arg",
			argv:           []string{"--registrar=porkbun", "koszek.com", "2371"},
			wantFlags:      []string{"--registrar=porkbun"},
			wantPositional: []string{"koszek.com", "2371"},
		},
		{
			name:           "DS fields stay positional with trailing flag",
			argv:           []string{"koszek.com", "2371", "13", "2", "ABCD", "--dry-run"},
			wantFlags:      []string{"--dry-run"},
			wantPositional: []string{"koszek.com", "2371", "13", "2", "ABCD"},
		},
		{
			name:           "delete flag takes its key tag, domain stays positional",
			argv:           []string{"koszek.com", "--delete", "2371"},
			wantFlags:      []string{"--delete", "2371"},
			wantPositional: []string{"koszek.com"},
		},
		{
			name:           "single dash form",
			argv:           []string{"-dry-run", "koszek.com"},
			wantFlags:      []string{"-dry-run"},
			wantPositional: []string{"koszek.com"},
		},
		{
			name:           "no args",
			argv:           []string{},
			wantFlags:      nil,
			wantPositional: nil,
		},
		{
			name:           "value flag at end with no value does not panic",
			argv:           []string{"koszek.com", "--registrar"},
			wantFlags:      []string{"--registrar"},
			wantPositional: []string{"koszek.com"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			flags, positional := splitArgs(tc.argv, valueFlags)
			if !reflect.DeepEqual(flags, tc.wantFlags) {
				t.Errorf("flags = %#v, want %#v", flags, tc.wantFlags)
			}
			if !reflect.DeepEqual(positional, tc.wantPositional) {
				t.Errorf("positional = %#v, want %#v", positional, tc.wantPositional)
			}
		})
	}
}
