// Copyright 2017 The Cockroach Authors.
//
// Use of this software is governed by the Business Source License
// included in the file licenses/BSL.txt.
//
// As of the Change Date specified in that file, in accordance with
// the Business Source License, use of this software will be governed
// by the Apache License, Version 2.0, included in the file
// licenses/APL.txt.

package stats

import (
	"context"
	"testing"

	"github.com/cockroachdb/cockroach/pkg/base"
	"github.com/cockroachdb/cockroach/pkg/sql/catalog/descpb"
	"github.com/cockroachdb/cockroach/pkg/sql/catalog/descs"
	"github.com/cockroachdb/cockroach/pkg/testutils/serverutils"
	"github.com/cockroachdb/cockroach/pkg/util/hlc"
	"github.com/cockroachdb/cockroach/pkg/util/leaktest"
	"github.com/cockroachdb/cockroach/pkg/util/log"
)

// TestCorruptStatsRefreshPath calls refreshCacheEntry directly after a cached
// table's statistics row is corrupted. It does not run the refresh inside the
// background goroutine, so a panic here is recovered by the test and is not a
// node crash.
func TestCorruptStatsRefreshPath(t *testing.T) {
	defer leaktest.AfterTest(t)()
	defer log.Scope(t).Close(t)

	ctx := context.Background()
	srv := serverutils.StartServerOnly(t, base.TestServerArgs{})
	defer srv.Stopper().Stop(ctx)
	s := srv.ApplicationLayer()
	db := s.InternalDB().(descs.DB)
	if _, err := initTestData(ctx, db.Executor()); err != nil {
		t.Fatal(err)
	}

	sc := NewTableStatisticsCache(10 /* cacheSize */, s.ClusterSettings(), db)
	tableID := descpb.ID(102)
	if _, err := sc.getTableStatsFromCache(ctx, tableID, nil /* forecast */, nil /* udtCols */); err != nil {
		t.Fatal(err)
	}
	if _, ok := lookupTableStats(ctx, sc, tableID); !ok {
		t.Fatal("expected statistics to be cached")
	}

	if _, err := db.Executor().Exec(ctx, "corrupt-stats", nil, /* txn */
		`UPDATE system.table_statistics SET "columnIDs" = ARRAY[NULL]::INT8[] WHERE "tableID" = $1`, tableID,
	); err != nil {
		t.Fatal(err)
	}

	p := catchPanic(func() {
		sc.refreshCacheEntry(ctx, tableID, hlc.MaxTimestamp)
	})
	if p != nil {
		t.Errorf("refreshCacheEntry panicked on corrupted statistics: %v", p)
		return
	}

	statsList, ok := lookupTableStats(ctx, sc, tableID)
	if !ok {
		t.Log("cache entry was removed after refresh")
		return
	}
	if len(statsList) != 0 {
		t.Errorf("corrupted statistic was kept: %d entries", len(statsList))
	}
}
