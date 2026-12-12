// Copyright 2026 Future Gadget Laboratories
// Use of this source code is governed by the Apache License, Version 2.0
// that can be found in the LICENSE file.

// Package all is the single binary-level registration point for FGDb features.
// Server test binaries keep their own imports when they need registrations.
package all

import (
	_ "github.com/cockroachdb/cockroach/pkg/fgdb/auditlog"
)
