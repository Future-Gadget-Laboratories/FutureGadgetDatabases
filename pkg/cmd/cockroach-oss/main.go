// Copyright 2014 The Cockroach Authors.
//
// Use of this software is governed by the Business Source License
// included in the file licenses/BSL.txt.
//
// As of the Change Date specified in that file, in accordance with
// the Business Source License, use of this software will be governed
// by the Apache License, Version 2.0, included in the file
// licenses/APL.txt.

// cockroach-oss is a legacy alias for tooling that expects the cockroach name;
// it is the same binary as //pkg/cmd/fgdb.
package main

import "github.com/cockroachdb/cockroach/pkg/fgdb/fgdbmain"

func main() {
	fgdbmain.Main()
}
