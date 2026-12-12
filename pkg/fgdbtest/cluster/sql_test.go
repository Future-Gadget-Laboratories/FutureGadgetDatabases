// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0. See licenses/APL.txt.

package cluster

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersion(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("/bin/sh is unavailable")
	}

	for _, distribution := range []string{"FGDb", "OSS"} {
		t.Run(distribution, func(t *testing.T) {
			binary := writeVersionStandIn(t, distribution)
			if err := Version(context.Background(), binary, "go1.21.12"); err != nil {
				t.Fatalf("Version() returned an error: %v", err)
			}
		})
	}
}

func TestRequireDistribution(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("/bin/sh is unavailable")
	}

	for _, distribution := range []string{"FGDb", "OSS"} {
		t.Run(distribution+" match", func(t *testing.T) {
			binary := writeVersionStandIn(t, distribution)
			if err := RequireDistribution(context.Background(), binary, "go1.21.12", distribution); err != nil {
				t.Fatalf("RequireDistribution() returned an error: %v", err)
			}
		})
	}

	binary := writeVersionStandIn(t, "OSS")
	if err := RequireDistribution(context.Background(), binary, "go1.21.12", "FGDb"); err == nil || !strings.Contains(err.Error(), "expected FGDb") {
		t.Fatalf("RequireDistribution() mismatch error = %v, want expected FGDb", err)
	}
	if err := RequireDistribution(context.Background(), binary, "go1.21.12", "CCL"); err == nil || !strings.Contains(err.Error(), `unsupported expected distribution "CCL"`) {
		t.Fatalf("RequireDistribution() unsupported error = %v, want unsupported distribution", err)
	}
}

func writeVersionStandIn(t *testing.T, distribution string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cockroach")
	script := fmt.Sprintf("#!/bin/sh\nprintf 'Build Tag: v23.2.15\\nDistribution: %s\\nBuild Type: release\\nGo Version: go1.21.12\\n'\n", distribution)
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("write stand-in binary: %v", err)
	}
	return path
}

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
