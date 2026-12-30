// Copyright 2026 Future Gadget Laboratories
// Use of this source code is governed by the Apache License, Version 2.0
// that can be found in the LICENSE file.

// Package fgdbmain provides the full FGDb binary entry point.
package fgdbmain

import (
	"github.com/cockroachdb/cockroach/pkg/cli"
	_ "github.com/cockroachdb/cockroach/pkg/fgdb/all"
	_ "github.com/cockroachdb/cockroach/pkg/ui/distoss"
)

// Main starts the full FGDb CLI with the OSS UI and FGDb registrations.
func Main() {
	cli.Main()
}
