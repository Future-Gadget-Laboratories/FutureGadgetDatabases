// Copyright 2026 Future Gadget Laboratories
// Use of this source code is governed by the Apache License, Version 2.0
// that can be found in the LICENSE file.

package fgdbmain

import (
	"testing"

	"github.com/cockroachdb/cockroach/pkg/build"
	"github.com/stretchr/testify/require"
)

func TestBuildDistribution(t *testing.T) {
	info := build.GetInfo()
	require.Equal(t, "FGDb", info.Distribution)
	require.Contains(t, info.Short(), "FGDb")
	require.Contains(t, info.Long(), "Distribution:     FGDb")
}
