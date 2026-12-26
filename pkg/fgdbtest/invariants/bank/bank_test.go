// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0. See licenses/APL.txt.

package bank

import (
	"context"
	"errors"
	"math"
	"strings"
	"sync"
	"sync/atomic"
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

func TestBankRejectsReversedOperationTime(t *testing.T) {
	cfg := pairCfg(time.Second)
	ops := []Op{
		transferAt(0, 1, 1, 3, 2, labels.ResultOK),
		readAt([]int64{9, 11}, 4, 5),
	}
	requireText(t, CheckHistory(ops, cfg), "return time is before the call")
	requireText(t, CheckConservation(ops, cfg), "return time is before the call")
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

func TestBankUnknownReadKeepsState(t *testing.T) {
	cfg := pairCfg(time.Second)
	first := transferAt(0, 1, 1, 1, 2, labels.ResultOK)
	unknownRead := Op{
		Kind: labels.KindRead, CallNS: 3, ReturnNS: 4, Result: labels.ResultUnknown,
	}
	second := transferAt(1, 0, 2, 5, 6, labels.ResultOK)
	valid := []Op{first, unknownRead, second, readAt([]int64{11, 9}, 7, 8)}
	if err := CheckHistory(valid, cfg); err != nil {
		t.Fatal(err)
	}
	invalid := []Op{first, unknownRead, second, readAt([]int64{10, 10}, 7, 8)}
	requireIllegal(t, CheckHistory(invalid, cfg))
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

func cheapConfig() Config {
	return Config{
		Accounts: minAccounts,
		Clients:  minClients,
		Ops:      minOps,
		Initial:  minInitial,
		Timeout:  time.Second,
	}
}

func TestConfigUpperBounds(t *testing.T) {
	accepted := []Config{
		cheapConfig(),
		{Accounts: maxAccounts, Clients: minClients, Ops: minOps, Initial: minInitial, Timeout: time.Second},
		{Accounts: minAccounts, Clients: maxClients, Ops: minOps, Initial: minInitial, Timeout: time.Second},
		{Accounts: minAccounts, Clients: minClients, Ops: maxOps, Initial: minInitial, Timeout: time.Second},
		{Accounts: minAccounts, Clients: minClients, Ops: minOps, Initial: maxInitial, Timeout: time.Second},
		{Accounts: minAccounts, Clients: minClients, Ops: minOps, Initial: minInitial, Timeout: maxTimeout},
		{Accounts: maxAccounts, Clients: maxClients, Ops: maxOps, Initial: maxInitial, Timeout: maxTimeout},
	}
	for _, cfg := range accepted {
		if err := cfg.validate(); err != nil {
			t.Fatalf("bound accounts=%d clients=%d ops=%d initial=%d: %v", cfg.Accounts, cfg.Clients, cfg.Ops, cfg.Initial, err)
		}
	}
	rejected := []struct {
		cfg   Config
		field string
	}{
		{Config{Accounts: maxAccounts + 1, Clients: minClients, Ops: minOps, Initial: minInitial, Timeout: time.Second}, "accounts"},
		{Config{Accounts: minAccounts, Clients: maxClients + 1, Ops: minOps, Initial: minInitial, Timeout: time.Second}, "clients"},
		{Config{Accounts: minAccounts, Clients: minClients, Ops: maxOps + 1, Initial: minInitial, Timeout: time.Second}, "ops"},
		{Config{Accounts: minAccounts, Clients: minClients, Ops: minOps, Initial: maxInitial + 1, Timeout: time.Second}, "initial"},
		{Config{Accounts: minAccounts, Clients: minClients, Ops: minOps, Initial: minInitial, Timeout: maxTimeout + time.Nanosecond}, "timeout"},
	}
	for _, tc := range rejected {
		bank := &touchBank{}
		ops, err := Run(context.Background(), bank, tc.cfg)
		requireText(t, err, configRejected)
		requireText(t, err, tc.field)
		if ops != nil || bank.hits.Load() != 0 {
			t.Fatalf("%s started: ops %v hits %d", tc.field, ops, bank.hits.Load())
		}
	}
}

func TestTotalBalanceOverflow(t *testing.T) {
	top := Config{Accounts: maxAccounts, Initial: maxInitial}
	total, err := totalBalance(top)
	if err != nil {
		t.Fatal(err)
	}
	amount, err := overdraft(top)
	next, addErr := addInt64(total, 1)
	if err != nil || addErr != nil || amount != next {
		t.Fatalf("overdraft %d total %d: %v %v", amount, total, err, addErr)
	}
	_, err = totalBalance(Config{Accounts: 2, Initial: math.MaxInt64})
	requireText(t, err, configRejected)
	if !errors.Is(err, errInt64Range) {
		t.Fatalf("cause: %v", err)
	}
	_, err = totalBalance(Config{Accounts: 1, Initial: math.MaxInt64})
	if err != nil {
		t.Fatal(err)
	}
	_, err = overdraft(Config{Accounts: 1, Initial: math.MaxInt64})
	if !errors.Is(err, errInt64Range) {
		t.Fatalf("overdraft: %v", err)
	}
}

func TestConservationSumOverflow(t *testing.T) {
	// MaxInt64+MaxInt64+5 wraps to 3 in int64. The expected total is also 3,
	// so an unchecked sum would accept the read.
	cfg := Config{Accounts: 3, Clients: 1, Ops: 1, Initial: 1, Timeout: time.Second}
	ops := []Op{
		transferAt(0, 1, 1, 1, 2, labels.ResultOK),
		readAt([]int64{math.MaxInt64, math.MaxInt64, 5}, 3, 4),
	}
	err := CheckConservation(ops, cfg)
	requireText(t, err, int64Range)
	if strings.Contains(err.Error(), cannotRun) {
		t.Fatal(err)
	}
}

func TestTransferCreditNoSuccessor(t *testing.T) {
	state := []int64{math.MaxInt64, math.MaxInt64}
	in := opIn{Kind: kindTransfer, From: 0, To: 1, Amount: 1}
	got := applyStep(t, state, in, opOut{Result: labels.ResultOK})
	wantSuccessors(t, got, 0)
}

func TestModelInitRejectsOverflow(t *testing.T) {
	got := Model(2, math.MaxInt64).Init()
	states, ok := got.([]interface{})
	if !ok || len(states) != 0 {
		t.Fatalf("init %#v", got)
	}
}

func TestModelInitRejectsValuesBelowMinimum(t *testing.T) {
	for _, tc := range []struct {
		accounts int
		initial  int64
	}{
		{accounts: minAccounts - 1, initial: minInitial},
		{accounts: minAccounts, initial: minInitial - 1},
	} {
		got := Model(tc.accounts, tc.initial).Init()
		states, ok := got.([]interface{})
		if !ok || len(states) != 0 {
			t.Fatalf("Model(%d, %d).Init() = %#v", tc.accounts, tc.initial, got)
		}
	}
}

func TestSameSeedSameOperationSequence(t *testing.T) {
	cfg := Config{
		Accounts: 4,
		Clients:  1,
		Ops:      24,
		Initial:  6,
		Seed:     42,
		Timeout:  time.Second,
	}
	left := runCalls(t, cfg)
	right := runCalls(t, cfg)
	if len(left) != cfg.Ops || !sameCalls(left, right) {
		t.Fatalf("sequence\n%v\n%v", left, right)
	}
}

func TestSplitmixIntnStaysInRange(t *testing.T) {
	rng := newSplitmix64(1, 0)
	for i := 0; i < 32; i++ {
		if got := rng.intn(1); got != 0 {
			t.Fatalf("intn(1) = %d", got)
		}
	}
	if rng.intn(0) != 0 || rng.intn(-5) != 0 {
		t.Fatal("non-positive bound")
	}
	wide := math.MaxInt
	rng = newSplitmix64(-7, 3)
	for i := 0; i < 32; i++ {
		got := rng.intn(wide)
		if got < 0 || got >= wide {
			t.Fatalf("intn out of range %d", got)
		}
	}
}

func TestSplitmixKnownVector(t *testing.T) {
	// Reference outputs of splitmix64.c for state 0 and 1234567.
	cases := []struct {
		state uint64
		want  []uint64
	}{
		{0, []uint64{0xe220a8397b1dcdaf, 0x6e789e6aa1b965f4}},
		{1234567, []uint64{6457827717110365317, 3203168211198807973}},
	}
	for _, tc := range cases {
		rng := &splitmix64{state: tc.state}
		for i, want := range tc.want {
			if got := rng.next(); got != want {
				t.Fatalf("state %d output %d = %#x, want %#x", tc.state, i, got, want)
			}
		}
	}
}

func TestSplitmixClientStreamsIndependent(t *testing.T) {
	// A client stream must not be another client's stream shifted by a few outputs.
	const draws = 16
	base := newSplitmix64(1, 0)
	baseOut := make([]uint64, draws+draws)
	for i := range baseOut {
		baseOut[i] = base.next()
	}
	other := newSplitmix64(1, 1)
	first := other.next()
	for i, v := range baseOut {
		if v == first {
			t.Fatalf("client 1 stream starts at client 0 output %d", i)
		}
	}
}

type touchBank struct {
	hits atomic.Int64
}

func (b *touchBank) Transfer(context.Context, int, int, int64) error {
	b.hits.Add(1)
	return nil
}

func (b *touchBank) ReadAll(context.Context) ([]int64, error) {
	b.hits.Add(1)
	return nil, nil
}

type recordedCall struct {
	kind   string
	from   int
	to     int
	amount int64
}

type callBank struct {
	mu    sync.Mutex
	calls []recordedCall
}

func (b *callBank) Transfer(_ context.Context, from, to int, amount int64) error {
	b.record(recordedCall{kind: kindTransfer, from: from, to: to, amount: amount})
	return nil
}

func (b *callBank) ReadAll(context.Context) ([]int64, error) {
	b.record(recordedCall{kind: labels.KindRead})
	return nil, nil
}

func (b *callBank) record(call recordedCall) {
	b.mu.Lock()
	b.calls = append(b.calls, call)
	b.mu.Unlock()
}

func (b *callBank) snapshot() []recordedCall {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]recordedCall, len(b.calls))
	copy(out, b.calls)
	return out
}

func runCalls(t *testing.T, cfg Config) []recordedCall {
	t.Helper()
	bank := &callBank{}
	if _, err := Run(context.Background(), bank, cfg); err != nil {
		t.Fatal(err)
	}
	return bank.snapshot()
}

func sameCalls(a, b []recordedCall) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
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

func TestModelStepUnknownReadKeepsState(t *testing.T) {
	state := []int64{10, 10}
	unknown := applyStep(t, state, opIn{Kind: labels.KindRead}, opOut{Result: labels.ResultUnknown})
	oneState(t, unknown, state)
	failed := applyStep(t, state, opIn{Kind: labels.KindRead}, opOut{Result: labels.ResultFail})
	wantSuccessors(t, failed, 0)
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
