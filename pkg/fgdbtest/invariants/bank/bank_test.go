// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0. See licenses/APL.txt.

package bank

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cockroachdb/cockroach/pkg/fgdbtest/labels"
	"github.com/cockroachdb/cockroach/pkg/fgdbtest/third_party/porcupine"
)

func referenceCfg() Config {
	return Config{
		Accounts: 5,
		Clients:  4,
		Ops:      50,
		Initial:  10,
		Seed:     1,
		Timeout:  30 * time.Second,
	}
}

func pairCfg(timeout time.Duration) Config {
	return Config{
		Accounts: 2,
		Clients:  1,
		Ops:      1,
		Initial:  10,
		Seed:     1,
		Timeout:  timeout,
	}
}

func mustRun(t *testing.T, bank Bank, cfg Config) []Op {
	t.Helper()
	ops, err := Run(context.Background(), bank, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return ops
}

func requireText(t *testing.T, err error, text string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), text) {
		t.Fatalf("%s: %v", text, err)
	}
}

func requireIllegal(t *testing.T, err error) {
	t.Helper()
	if err == nil || strings.Contains(err.Error(), cannotRun) {
		t.Fatalf("linearizability: %v", err)
	}
	requireText(t, err, string(porcupine.Illegal))
}

type scriptStep struct {
	kind   string
	from   int
	to     int
	amount int64
}

func drive(bank Bank, steps []scriptStep) ([]Op, error) {
	rec := &recorder{}
	w := &worker{ctx: context.Background(), bank: bank, rec: rec}
	for _, step := range steps {
		var err error
		if step.kind == labels.KindRead {
			err = w.read()
		} else {
			err = w.exec(step.from, step.to, step.amount)
		}
		if err != nil {
			return rec.snapshot(), err
		}
	}
	return rec.snapshot(), nil
}

func TestBankLinearizableConcurrentTransfers(t *testing.T) {
	cfg := referenceCfg()
	ops := mustRun(t, newMemBank(cfg.Accounts, cfg.Initial), cfg)
	if len(ops) != cfg.Clients*cfg.Ops {
		t.Fatalf("ops %d", len(ops))
	}
	assertStamps(t, ops)
	if err := CheckHistory(ops, cfg); err != nil {
		t.Fatal(err)
	}
	if err := CheckConservation(ops, cfg); err != nil {
		t.Fatal(err)
	}
	if !hasResult(ops, kindTransfer, labels.ResultFail) {
		t.Fatal("history has no insufficient-funds transfer")
	}
}

func TestBankConservationEveryRead(t *testing.T) {
	cfg := referenceCfg()
	ops := mustRun(t, newMemBank(cfg.Accounts, cfg.Initial), cfg)
	if err := CheckConservation(ops, cfg); err != nil {
		t.Fatal(err)
	}
	if !hasResult(ops, labels.KindRead, labels.ResultOK) {
		t.Fatal("history has no successful read")
	}
}

func TestBankDetectsTornTransfer(t *testing.T) {
	ops, err := drive(newTornBank(2, 10), []scriptStep{
		{kind: kindTransfer, from: 0, to: 1, amount: 1},
		{kind: labels.KindRead},
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg := pairCfg(30 * time.Second)
	requireIllegal(t, CheckHistory(ops, cfg))
	err = CheckConservation(ops, cfg)
	if err == nil || strings.Contains(err.Error(), cannotRun) {
		t.Fatalf("conservation: %v", err)
	}
}

func TestBankDetectsLostUpdate(t *testing.T) {
	ops, err := drive(newLostBank(2, 10), []scriptStep{
		{kind: kindTransfer, from: 0, to: 1, amount: 1},
		{kind: kindTransfer, from: 0, to: 1, amount: 1},
		{kind: labels.KindRead},
	})
	if err != nil {
		t.Fatal(err)
	}
	requireIllegal(t, CheckHistory(ops, pairCfg(30*time.Second)))
}

func TestStaleReadRejected(t *testing.T) {
	ops := []Op{
		transferAt(0, 1, 1, 1, 2, labels.ResultOK),
		readAt([]int64{10, 10}, 3, 4),
	}
	requireIllegal(t, CheckHistory(ops, pairCfg(time.Second)))
}

func TestBankRejectsEmptyHistory(t *testing.T) {
	cfg := pairCfg(time.Second)
	requireText(t, CheckHistory(nil, cfg), cannotRun)
	requireText(t, CheckConservation(nil, cfg), cannotRun)
}

func TestBankRejectsNoReads(t *testing.T) {
	cfg := pairCfg(time.Second)
	ops := []Op{transferAt(0, 1, 1, 1, 2, labels.ResultOK)}
	requireText(t, CheckHistory(ops, cfg), cannotRun)
	requireText(t, CheckConservation(ops, cfg), cannotRun)
}

func TestBankRejectsNoTransfers(t *testing.T) {
	cfg := pairCfg(time.Second)
	ops := []Op{readAt([]int64{10, 10}, 1, 2)}
	requireText(t, CheckHistory(ops, cfg), cannotRun)
	requireText(t, CheckConservation(ops, cfg), cannotRun)
}

func TestBankUnknownOutcomeBothBranches(t *testing.T) {
	cfg := pairCfg(time.Second)
	base := transferAt(0, 1, 1, 1, 2, labels.ResultOK)
	unknown := transferAt(0, 1, 4, 3, 4, labels.ResultUnknown)
	if err := CheckHistory([]Op{base, unknown, readAt([]int64{5, 15}, 5, 6)}, cfg); err != nil {
		t.Fatal(err)
	}
	if err := CheckHistory([]Op{base, unknown, readAt([]int64{9, 11}, 5, 6)}, cfg); err != nil {
		t.Fatal(err)
	}
	requireIllegal(t, CheckHistory([]Op{base, unknown, readAt([]int64{0, 20}, 5, 6)}, cfg))
}

func TestBankTimeoutIsError(t *testing.T) {
	// The model blocks until the checker cancels. That cancel is the timeout.
	// The result is an error. This test does not skip.
	ops := []Op{
		transferAt(0, 1, 1, 1, 2, labels.ResultOK),
		readAt([]int64{9, 11}, 3, 4),
	}
	err := checkHistory(ops, pairCfg(time.Nanosecond), true)
	requireText(t, err, string(porcupine.Unknown))
}

func TestConfigRejected(t *testing.T) {
	cases := []Config{
		{Accounts: 1, Clients: 1, Ops: 1, Initial: 1, Timeout: time.Second},
		{Accounts: 2, Clients: 0, Ops: 1, Initial: 1, Timeout: time.Second},
		{Accounts: 2, Clients: 1, Ops: 0, Initial: 1, Timeout: time.Second},
		{Accounts: 2, Clients: 1, Ops: 1, Initial: 0, Timeout: time.Second},
		{Accounts: 2, Clients: 1, Ops: 1, Initial: 1, Timeout: 0},
	}
	for _, cfg := range cases {
		if _, err := Run(context.Background(), newMemBank(2, 1), cfg); err == nil {
			t.Fatalf("accepted accounts=%d clients=%d ops=%d initial=%d", cfg.Accounts, cfg.Clients, cfg.Ops, cfg.Initial)
		}
	}
}

func TestModelStepOK(t *testing.T) {
	state := []int64{10, 10}
	in := opIn{Kind: kindTransfer, From: 0, To: 1, Amount: 3}
	got := applyStep(t, state, in, opOut{Result: labels.ResultOK})
	oneState(t, got, []int64{7, 13})
	exact := applyStep(t, state, opIn{Kind: kindTransfer, From: 0, To: 1, Amount: 10}, opOut{Result: labels.ResultOK})
	oneState(t, exact, []int64{0, 20})
	short := applyStep(t, state, opIn{Kind: kindTransfer, From: 0, To: 1, Amount: 11}, opOut{Result: labels.ResultOK})
	wantSuccessors(t, short, 0)
}

func TestModelStepFail(t *testing.T) {
	state := []int64{10, 10}
	got := applyStep(t, state, opIn{Kind: kindTransfer, From: 0, To: 1, Amount: 11}, opOut{Result: labels.ResultFail})
	oneState(t, got, []int64{10, 10})
	bad := applyStep(t, state, opIn{Kind: kindTransfer, From: 0, To: 1, Amount: 3}, opOut{Result: labels.ResultFail})
	wantSuccessors(t, bad, 0)
}

func TestModelStepUnknown(t *testing.T) {
	state := []int64{10, 10}
	got := applyStep(t, state, opIn{Kind: kindTransfer, From: 0, To: 1, Amount: 3}, opOut{Result: labels.ResultUnknown})
	wantSuccessors(t, got, 2)
	oneOf(t, got[0], []int64{10, 10})
	oneOf(t, got[1], []int64{7, 13})
	only := applyStep(t, state, opIn{Kind: kindTransfer, From: 0, To: 1, Amount: 11}, opOut{Result: labels.ResultUnknown})
	oneState(t, only, []int64{10, 10})
}

func TestModelStepReadMismatch(t *testing.T) {
	state := []int64{10, 10}
	bad := applyStep(t, state, opIn{Kind: labels.KindRead}, opOut{Result: labels.ResultOK, Balances: []int64{9, 11}})
	wantSuccessors(t, bad, 0)
	got := applyStep(t, state, opIn{Kind: labels.KindRead}, opOut{Result: labels.ResultOK, Balances: []int64{10, 10}})
	oneState(t, got, state)
	other := applyStep(t, state, opIn{Kind: labels.KindRead}, opOut{Result: labels.ResultFail, Balances: state})
	wantSuccessors(t, other, 0)
}

func TestModelStepStateUntouched(t *testing.T) {
	state := []int64{10, 10}
	_ = applyStep(t, state, opIn{Kind: kindTransfer, From: 0, To: 1, Amount: 3}, opOut{Result: labels.ResultOK})
	_ = applyStep(t, state, opIn{Kind: kindTransfer, From: 0, To: 1, Amount: 3}, opOut{Result: labels.ResultUnknown})
	if !sameBalances(state, []int64{10, 10}) {
		t.Fatalf("state %v", state)
	}
}

func TestRunStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	bank := &cancelBank{entered: make(chan struct{})}
	errCh := make(chan error, 1)
	go func() {
		_, err := Run(ctx, bank, referenceCfg())
		errCh <- err
	}()
	select {
	case <-bank.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("client did not start")
	}
	cancel()
	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancel: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
}

type cancelBank struct {
	once    sync.Once
	entered chan struct{}
}

func (b *cancelBank) Transfer(ctx context.Context, _, _ int, _ int64) error {
	b.mark()
	return waitCtx(ctx)
}

func (b *cancelBank) ReadAll(ctx context.Context) ([]int64, error) {
	b.mark()
	return nil, waitCtx(ctx)
}

func (b *cancelBank) mark() {
	b.once.Do(func() { close(b.entered) })
}

func waitCtx(ctx context.Context) error {
	<-ctx.Done()
	return ctx.Err()
}

func transferAt(from, to int, amount, call, ret int64, result string) Op {
	return Op{
		Kind: kindTransfer, From: from, To: to, Amount: amount,
		CallNS: call, ReturnNS: ret, Result: result,
	}
}

func readAt(bals []int64, call, ret int64) Op {
	return Op{
		Kind: labels.KindRead, Balances: bals,
		CallNS: call, ReturnNS: ret, Result: labels.ResultOK,
	}
}

func assertStamps(t *testing.T, ops []Op) {
	t.Helper()
	seen := make(map[int64]struct{}, len(ops)*2)
	for _, op := range ops {
		if op.ReturnNS <= op.CallNS {
			t.Fatalf("stamp order call %d return %d", op.CallNS, op.ReturnNS)
		}
		noteStamp(t, seen, op.CallNS)
		noteStamp(t, seen, op.ReturnNS)
	}
}

func noteStamp(t *testing.T, seen map[int64]struct{}, stamp int64) {
	t.Helper()
	if _, dup := seen[stamp]; dup {
		t.Fatalf("duplicate stamp %d", stamp)
	}
	seen[stamp] = struct{}{}
}

func applyStep(t *testing.T, state []int64, in opIn, out opOut) []interface{} {
	t.Helper()
	before := cloneBalances(state)
	got := stepBalances(state, in, out)
	if !sameBalances(state, before) {
		t.Fatalf("state mutated: %v", state)
	}
	for _, next := range got {
		bal, ok := next.([]int64)
		if !ok || len(bal) == 0 {
			t.Fatalf("bad successor %T", next)
		}
		saved := bal[0]
		bal[0] = saved + 1
		if !sameBalances(state, before) {
			t.Fatal("step returned an alias of the input state")
		}
		bal[0] = saved
	}
	return got
}

func wantSuccessors(t *testing.T, got []interface{}, n int) {
	t.Helper()
	if len(got) != n {
		t.Fatalf("successors %d", len(got))
	}
}

func oneState(t *testing.T, got []interface{}, want []int64) {
	t.Helper()
	wantSuccessors(t, got, 1)
	oneOf(t, got[0], want)
}

func oneOf(t *testing.T, got interface{}, want []int64) {
	t.Helper()
	bal, ok := got.([]int64)
	if !ok || !sameBalances(bal, want) {
		t.Fatalf("state %v", got)
	}
}
