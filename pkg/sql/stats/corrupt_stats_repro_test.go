// Copyright 2017 The Cockroach Authors.
//
// Use of this software is governed by the Business Source License
// included in the file licenses/BSL.txt.
//
// As of the Change Date specified in that file, in accordance with
// the Business Source License, use of this software will be governed
// by the Apache License, Version 2.0, included in the file
// licenses/APL.txt.

// Reproductions for PAR-203 (N-052).

package stats

import (
	"testing"
	"time"

	"github.com/cockroachdb/cockroach/pkg/sql/sem/tree"
	"github.com/cockroachdb/cockroach/pkg/sql/types"
	"github.com/cockroachdb/cockroach/pkg/util/protoutil"
)

func catchPanic(f func()) (r interface{}) {
	defer func() { r = recover() }()
	f()
	return nil
}

func baseRow(t *testing.T, columnIDs *tree.DArray, histogram tree.Datum) tree.Datums {
	ts, err := tree.MakeDTimestamp(time.Unix(0, 0).UTC(), time.Microsecond)
	if err != nil {
		t.Fatal(err)
	}
	return tree.Datums{
		tree.NewDInt(1), // tableID
		tree.NewDInt(1), // statisticID
		tree.DNull,      // name
		columnIDs,
		ts,
		tree.NewDInt(10), // rowCount
		tree.NewDInt(5),  // distinctCount
		tree.NewDInt(0),  // nullCount
		tree.NewDInt(4),  // avgSize
		tree.DNull,       // partialPredicate
		histogram,
		tree.DNull, // fullStatisticID
	}
}

func TestCorruptStatsNullColumnID(t *testing.T) {
	ids := tree.NewDArray(types.Int)
	if err := ids.Append(tree.DNull); err != nil {
		t.Fatal(err)
	}
	var perr error
	p := catchPanic(func() {
		_, perr = NewTableStatisticProto(baseRow(t, ids, tree.DNull), true)
	})
	if p != nil {
		t.Errorf("NULL columnIDs element panicked: %v", p)
	}
	if perr == nil && p == nil {
		t.Errorf("NULL columnIDs element was accepted")
	}
}

func TestCorruptStatsNilHistogramColumnType(t *testing.T) {
	hd := &HistogramData{
		Buckets: []HistogramData_Bucket{{NumEq: 1, UpperBound: []byte{0x01}}},
	}
	b, err := protoutil.Marshal(hd)
	if err != nil {
		t.Fatal(err)
	}
	ids := tree.NewDArray(types.Int)
	if err := ids.Append(tree.NewDInt(1)); err != nil {
		t.Fatal(err)
	}
	stat := &TableStatistic{}
	var decodeErr error
	p := catchPanic(func() {
		proto, err := NewTableStatisticProto(baseRow(t, ids, tree.NewDBytes(tree.DBytes(b))), true)
		if err != nil {
			decodeErr = err
			return
		}
		stat.TableStatisticProto = *proto
		decodeErr = DecodeHistogramBuckets(stat)
	})
	if p != nil {
		t.Errorf("histogram with nil ColumnType panicked: %v", p)
	} else if decodeErr == nil {
		t.Error("histogram with nil ColumnType was accepted")
	}
}

func TestCorruptStatsMissingHistogramData(t *testing.T) {
	if err := DecodeHistogramBuckets(&TableStatistic{}); err == nil {
		t.Error("missing histogram data was accepted")
	}
	if _, err := decodeUpperBound(nil, &tree.DatumAlloc{}, nil); err == nil {
		t.Error("missing upper bound type was accepted")
	}
}

func TestValidStatsDecode(t *testing.T) {
	ids := tree.NewDArray(types.Int)
	if err := ids.Append(tree.NewDInt(1)); err != nil {
		t.Fatal(err)
	}
	bound, err := EncodeUpperBound(tree.NewDInt(7))
	if err != nil {
		t.Fatal(err)
	}
	data, err := protoutil.Marshal(&HistogramData{
		ColumnType: types.Int,
		Buckets:    []HistogramData_Bucket{{NumEq: 1, UpperBound: bound}},
	})
	if err != nil {
		t.Fatal(err)
	}
	proto, err := NewTableStatisticProto(baseRow(t, ids, tree.NewDBytes(tree.DBytes(data))), true)
	if err != nil {
		t.Fatal(err)
	}
	stat := &TableStatistic{TableStatisticProto: *proto}
	if err := DecodeHistogramBuckets(stat); err != nil {
		t.Fatal(err)
	}
	if len(stat.ColumnIDs) != 1 || stat.ColumnIDs[0] != 1 || len(stat.Histogram) != 1 {
		t.Fatalf("unexpected decoded statistic: %+v", stat)
	}
	upper, ok := stat.Histogram[0].UpperBound.(*tree.DInt)
	if !ok || *upper != 7 || stat.Histogram[0].NumEq != 1 {
		t.Fatalf("unexpected histogram bucket: %+v", stat.Histogram[0])
	}
}

func TestEmptyHistogramWithoutColumnType(t *testing.T) {
	stat := &TableStatistic{TableStatisticProto: TableStatisticProto{HistogramData: &HistogramData{}}}
	if err := DecodeHistogramBuckets(stat); err != nil {
		t.Fatal(err)
	}
}
