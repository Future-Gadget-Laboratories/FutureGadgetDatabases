// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0. See licenses/APL.txt.

package cluster

import "testing"

func TestParseDistribution(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
		ok   bool
	}{
		{name: "FGDb", text: "Build Tag: v23.2.15\nDistribution: FGDb\n", want: "FGDb", ok: true},
		{name: "OSS", text: "Distribution: OSS\n", want: "OSS", ok: true},
		{name: "trimmed value", text: "Distribution:  FGDb  \n", want: "FGDb", ok: true},
		{name: "missing", text: "Build Tag: v23.2.15\n"},
		{name: "empty", text: "Distribution:   \n"},
		{name: "suffix", text: "Distribution: FGDbX\n"},
		{name: "other value", text: "Distribution: CCL\n"},
		{name: "duplicate", text: "Distribution: FGDb\nDistribution: OSS\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseDistribution(tc.text)
			if got != tc.want || ok != tc.ok {
				t.Fatalf("parseDistribution(%q) = (%q, %t), want (%q, %t)", tc.text, got, ok, tc.want, tc.ok)
			}
		})
	}
}
