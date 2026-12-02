// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0. See licenses/APL.txt.

// Package bank is a test-only Porcupine workload for a multi-account bank.
// The feature page is docs/fgdb/features/bank-invariant-test.md.
package bank

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cockroachdb/cockroach/pkg/fgdbtest/labels"
	"github.com/cockroachdb/cockroach/pkg/fgdbtest/third_party/porcupine"
)

const (
	kindTransfer   = "transfer"
	cannotRun      = "cannot run"
	configRejected = "bank config"

	minAccounts = 2
	minClients  = 1
	minOps      = 1
	minInitial  = 1
	opChoices   = 2
)

// ErrInsufficientFunds means a transfer did not apply.
// Every balance stays as it was. See docs/fgdb/features/bank-invariant-test.md.
var ErrInsufficientFunds = errors.New("insufficient funds")

// Bank moves money between accounts and returns every balance.
// See docs/fgdb/features/bank-invariant-test.md.
type Bank interface {
	// Transfer moves amount from one account to another.
	// ErrInsufficientFunds means the source could not cover amount and no balance changed.
	Transfer(ctx context.Context, from, to int, amount int64) error
	// ReadAll returns a snapshot of every balance.
	ReadAll(ctx context.Context) ([]int64, error)
}

// Config bounds one Run and the checker that reads its history.
// See docs/fgdb/features/bank-invariant-test.md.
type Config struct {
	Accounts int
	Clients  int
	Ops      int
	Initial  int64
	Seed     int64
	Timeout  time.Duration
}

// Op is one recorded client call.
// CallNS and ReturnNS come from one monotonic clock for the whole run.
// See docs/fgdb/features/bank-invariant-test.md.
type Op struct {
	Client   int
	Kind     string
	From     int
	To       int
	Amount   int64
	Balances []int64
	CallNS   int64
	ReturnNS int64
	Result   string
}

type opIn struct {
	Kind   string
	From   int
	To     int
	Amount int64
}

type opOut struct {
	Result   string
	Balances []int64
}

func (c Config) validate() error {
	if c.Accounts < minAccounts {
		return configErr("accounts", c.Accounts)
	}
	if c.Clients < minClients {
		return configErr("clients", c.Clients)
	}
	if c.Ops < minOps {
		return configErr("ops", c.Ops)
	}
	if c.Initial < minInitial {
		return configErr("initial", c.Initial)
	}
	if c.Timeout <= 0 {
		return configErr("timeout", c.Timeout.String())
	}
	return nil
}

func configErr(field string, value interface{}) error {
	return fmt.Errorf("%s: %s %v", configRejected, field, value)
}

// Run drives cfg.Clients concurrent clients for cfg.Ops calls each.
// Each client has its own seeded RNG. Goroutines are joined before Run returns.
// See docs/fgdb/features/bank-invariant-test.md.
func Run(ctx context.Context, bank Bank, cfg Config) ([]Op, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	rec := &recorder{}
	var wg sync.WaitGroup
	errs := make(chan error, cfg.Clients)
	group := launch{ctx: ctx, bank: bank, cfg: cfg, rec: rec, wg: &wg, errs: errs}
	for id := 0; id < cfg.Clients; id++ {
		group.start(id)
	}
	wg.Wait()
	close(errs)
	return rec.snapshot(), joinErrs(errs)
}

type launch struct {
	ctx  context.Context
	bank Bank
	cfg  Config
	rec  *recorder
	wg   *sync.WaitGroup
	errs chan error
}

func (l launch) start(clientID int) {
	l.wg.Add(1)
	go func() {
		defer l.wg.Done()
		w := &worker{
			ctx:      l.ctx,
			bank:     l.bank,
			cfg:      l.cfg,
			clientID: clientID,
			rec:      l.rec,
			rng:      rand.New(rand.NewSource(l.cfg.Seed + int64(clientID))),
		}
		if err := w.run(); err != nil {
			l.errs <- err
		}
	}()
}

func joinErrs(errs <-chan error) error {
	var joined error
	for err := range errs {
		joined = errors.Join(joined, err)
	}
	return joined
}

type worker struct {
	ctx      context.Context
	bank     Bank
	cfg      Config
	clientID int
	rec      *recorder
	rng      *rand.Rand
}

func (w *worker) run() error {
	for n := 0; n < w.cfg.Ops; n++ {
		if err := w.ctx.Err(); err != nil {
			return clientErr(w.clientID, err)
		}
		if err := w.one(n); err != nil {
			return err
		}
	}
	return nil
}

func (w *worker) one(n int) error {
	// The first call of client 0 moves more than the whole bank, so the
	// history contains an insufficient-funds failure on every schedule.
	if n == 0 && w.clientID == 0 {
		from, to := pickPair(w.rng, w.cfg.Accounts)
		return w.exec(from, to, overdraft(w.cfg))
	}
	if w.rng.Intn(opChoices) == 0 {
		return w.read()
	}
	from, to := pickPair(w.rng, w.cfg.Accounts)
	amount := 1 + int64(w.rng.Intn(int(w.cfg.Initial)))
	return w.exec(from, to, amount)
}

func (w *worker) read() error {
	return w.span(labels.KindRead, 0, 0, 0, func() (string, []int64, error) {
		bals, err := w.bank.ReadAll(w.ctx)
		if err != nil {
			return labels.ResultUnknown, nil, err
		}
		return labels.ResultOK, cloneBalances(bals), nil
	})
}

func (w *worker) exec(from, to int, amount int64) error {
	return w.span(kindTransfer, from, to, amount, func() (string, []int64, error) {
		err := w.bank.Transfer(w.ctx, from, to, amount)
		return transferResult(err), nil, err
	})
}

func (w *worker) span(kind string, from, to int, amount int64, call func() (string, []int64, error)) error {
	start := w.rec.stamp()
	result, bals, err := call()
	w.rec.add(Op{
		Client:   w.clientID,
		Kind:     kind,
		From:     from,
		To:       to,
		Amount:   amount,
		Balances: bals,
		CallNS:   start,
		ReturnNS: w.rec.stamp(),
		Result:   result,
	})
	return stopErr(w.clientID, err)
}

func pickPair(rng *rand.Rand, accounts int) (int, int) {
	from := rng.Intn(accounts)
	to := rng.Intn(accounts - 1)
	if to >= from {
		to++
	}
	return from, to
}

func overdraft(cfg Config) int64 {
	return cfg.Initial*int64(cfg.Accounts) + 1
}

func transferResult(err error) string {
	switch {
	case err == nil:
		return labels.ResultOK
	case errors.Is(err, ErrInsufficientFunds):
		return labels.ResultFail
	default:
		return labels.ResultUnknown
	}
}

func stopErr(clientID int, err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return clientErr(clientID, err)
	}
	return nil
}

func clientErr(clientID int, err error) error {
	return fmt.Errorf("bank client %d: %w", clientID, err)
}

// recorder stamps every call and return from one counter so the history
// order never depends on the wall clock.
type recorder struct {
	clock atomic.Int64
	mu    sync.Mutex
	ops   []Op
}

func (r *recorder) stamp() int64 {
	return r.clock.Add(1)
}

func (r *recorder) add(op Op) {
	r.mu.Lock()
	r.ops = append(r.ops, op)
	r.mu.Unlock()
}

func (r *recorder) snapshot() []Op {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Op, len(r.ops))
	copy(out, r.ops)
	return out
}

// CheckHistory reports whether ops is linearizable for cfg.
// An empty history, a history with no successful read or transfer, and a
// checker timeout are errors. The check does not skip.
// See docs/fgdb/features/bank-invariant-test.md.
func CheckHistory(ops []Op, cfg Config) error {
	return checkHistory(ops, cfg, false)
}

func checkHistory(ops []Op, cfg Config, block bool) error {
	if err := guardHistory(ops); err != nil {
		return err
	}
	if err := cfg.validate(); err != nil {
		return err
	}
	model := Model(cfg.Accounts, cfg.Initial)
	if block {
		model = blockingModel()
	}
	result := porcupine.CheckOperationsTimeout(model, toHistory(ops), cfg.Timeout)
	if result != porcupine.Ok {
		return porcupineResult(result)
	}
	return nil
}

// CheckConservation reports whether every successful read sums to
// Accounts*Initial and contains no negative balance.
// See docs/fgdb/features/bank-invariant-test.md.
func CheckConservation(ops []Op, cfg Config) error {
	if err := guardHistory(ops); err != nil {
		return err
	}
	if err := cfg.validate(); err != nil {
		return err
	}
	total := cfg.Initial * int64(cfg.Accounts)
	for _, op := range ops {
		if err := conserveOp(op, cfg.Accounts, total); err != nil {
			return err
		}
	}
	return nil
}

func guardHistory(ops []Op) error {
	if len(ops) == 0 {
		return refuseHistory("history is empty")
	}
	if !hasResult(ops, labels.KindRead, labels.ResultOK) {
		return refuseHistory("history has no successful read")
	}
	if !hasResult(ops, kindTransfer, labels.ResultOK) {
		return refuseHistory("history has no successful transfer")
	}
	return nil
}

func refuseHistory(reason string) error {
	return fmt.Errorf("bank check %s: %s", cannotRun, reason)
}

func hasResult(ops []Op, kind, result string) bool {
	for _, op := range ops {
		if op.Kind == kind && op.Result == result {
			return true
		}
	}
	return false
}

func conserveOp(op Op, accounts int, total int64) error {
	if op.Kind != labels.KindRead || op.Result != labels.ResultOK {
		return nil
	}
	if len(op.Balances) != accounts {
		return fmt.Errorf("read has %d balances, want %d", len(op.Balances), accounts)
	}
	var sum int64
	for _, bal := range op.Balances {
		if bal < 0 {
			return fmt.Errorf("negative balance %d", bal)
		}
		sum += bal
	}
	if sum != total {
		return fmt.Errorf("balance sum %d, want %d", sum, total)
	}
	return nil
}

func toHistory(ops []Op) []porcupine.Operation {
	history := make([]porcupine.Operation, len(ops))
	for i, op := range ops {
		history[i] = porcupine.Operation{
			ClientId: op.Client,
			Input:    opIn{Kind: op.Kind, From: op.From, To: op.To, Amount: op.Amount},
			Call:     op.CallNS,
			Output:   opOut{Result: op.Result, Balances: cloneBalances(op.Balances)},
			Return:   op.ReturnNS,
		}
	}
	return history
}

func porcupineResult(result porcupine.CheckResult) error {
	return fmt.Errorf("porcupine check returned %s", result)
}

// Model is the sequential bank specification.
// State is a balance vector. It is copied on every step and never mutated.
// An unknown transfer yields both the applied and the unchanged state.
// See docs/fgdb/features/bank-invariant-test.md.
func Model(accounts int, initial int64) porcupine.Model {
	spec := porcupine.NondeterministicModel{
		Init: func() []interface{} {
			return []interface{}{fillBalances(accounts, initial)}
		},
		Step:  stepModel,
		Equal: equalBalances,
	}
	return spec.ToModel()
}

// blockingModel waits until the checker cancels its context.
// The checker does that when the timeout fires, so the result is Unknown.
func blockingModel() porcupine.Model {
	spec := porcupine.NondeterministicModel{
		Init: func() []interface{} {
			return []interface{}{[]int64{}}
		},
		StepContext: func(ctx context.Context, _, _, _ interface{}) []interface{} {
			<-ctx.Done()
			return nil
		},
		Equal: equalBalances,
	}
	return spec.ToModel()
}

func stepModel(state, input, output interface{}) []interface{} {
	bal, ok := state.([]int64)
	if !ok {
		return nil
	}
	in, ok := input.(opIn)
	if !ok {
		return nil
	}
	out, ok := output.(opOut)
	if !ok {
		return nil
	}
	return stepBalances(bal, in, out)
}

func equalBalances(a, b interface{}) bool {
	left, ok := a.([]int64)
	if !ok {
		return false
	}
	right, ok := b.([]int64)
	if !ok {
		return false
	}
	return sameBalances(left, right)
}

func stepBalances(state []int64, in opIn, out opOut) []interface{} {
	switch in.Kind {
	case kindTransfer:
		return stepTransfer(state, in, out)
	case labels.KindRead:
		return stepRead(state, out)
	default:
		return nil
	}
}

func stepRead(state []int64, out opOut) []interface{} {
	if out.Result != labels.ResultOK {
		return nil
	}
	if !sameBalances(state, out.Balances) {
		return nil
	}
	return []interface{}{cloneBalances(state)}
}

func stepTransfer(state []int64, in opIn, out opOut) []interface{} {
	if !transferIndexes(state, in) {
		return nil
	}
	switch out.Result {
	case labels.ResultOK:
		return transferOK(state, in)
	case labels.ResultFail:
		return transferFail(state, in)
	case labels.ResultUnknown:
		return transferUnknown(state, in)
	default:
		return nil
	}
}

func transferIndexes(state []int64, in opIn) bool {
	if in.Amount < 1 || in.From == in.To {
		return false
	}
	if in.From < 0 || in.To < 0 {
		return false
	}
	return in.From < len(state) && in.To < len(state)
}

func transferOK(state []int64, in opIn) []interface{} {
	if state[in.From] < in.Amount {
		return nil
	}
	next := cloneBalances(state)
	next[in.From] -= in.Amount
	next[in.To] += in.Amount
	return []interface{}{next}
}

func transferFail(state []int64, in opIn) []interface{} {
	if state[in.From] >= in.Amount {
		return nil
	}
	return []interface{}{cloneBalances(state)}
}

func transferUnknown(state []int64, in opIn) []interface{} {
	held := cloneBalances(state)
	moved := transferOK(state, in)
	if len(moved) == 0 {
		return []interface{}{held}
	}
	return []interface{}{held, moved[0]}
}

func fillBalances(n int, initial int64) []int64 {
	bal := make([]int64, n)
	for i := range bal {
		bal[i] = initial
	}
	return bal
}

func cloneBalances(src []int64) []int64 {
	if src == nil {
		return nil
	}
	dst := make([]int64, len(src))
	copy(dst, src)
	return dst
}

func sameBalances(a, b []int64) bool {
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

func validAccounts(bal []int64, from, to int, amount int64) error {
	if amount < 1 || from == to {
		return badTransfer(from, to, amount)
	}
	if from < 0 || to < 0 || from >= len(bal) || to >= len(bal) {
		return badTransfer(from, to, amount)
	}
	return nil
}

func badTransfer(from, to int, amount int64) error {
	return fmt.Errorf("transfer %d -> %d amount %d", from, to, amount)
}

func lockedBalances(ctx context.Context, mu *sync.Mutex, bal []int64) ([]int64, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	mu.Lock()
	defer mu.Unlock()
	return cloneBalances(bal), nil
}
