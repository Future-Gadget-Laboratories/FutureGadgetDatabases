// Copyright 2026 Future Gadget Laboratories.
//
// Licensed under the Apache License, Version 2.0. See licenses/APL.txt.

package bank

import (
	"context"
	"errors"
	"sync"
	"testing"
)

// memBank is a correct bank. The mutex covers each transfer and each read.
type memBank struct {
	mu  sync.Mutex
	bal []int64
}

func newMemBank(n int, initial int64) *memBank {
	return &memBank{bal: fillBalances(n, initial)}
}

func (b *memBank) Transfer(ctx context.Context, from, to int, amount int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := validAccounts(b.bal, from, to, amount); err != nil {
		return err
	}
	if b.bal[from] < amount {
		return ErrInsufficientFunds
	}
	b.bal[from] -= amount
	b.bal[to] += amount
	return nil
}

func (b *memBank) ReadAll(ctx context.Context) ([]int64, error) {
	return lockedBalances(ctx, &b.mu, b.bal)
}

// tornBank debits immediately and withholds the credit until the next transfer.
// ReadAll therefore observes the debit without the credit.
type tornBank struct {
	mu      sync.Mutex
	bal     []int64
	pendTo  int
	pendAmt int64
	pending bool
}

func newTornBank(n int, initial int64) *tornBank {
	return &tornBank{bal: fillBalances(n, initial)}
}

func (b *tornBank) Transfer(ctx context.Context, from, to int, amount int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := validAccounts(b.bal, from, to, amount); err != nil {
		return err
	}
	// A read that arrives while pending is set sees the debit only.
	if b.pending {
		b.bal[b.pendTo] += b.pendAmt
		b.pending = false
	}
	if b.bal[from] < amount {
		return ErrInsufficientFunds
	}
	b.bal[from] -= amount
	b.pendTo = to
	b.pendAmt = amount
	b.pending = true
	return nil
}

func (b *tornBank) ReadAll(ctx context.Context) ([]int64, error) {
	return lockedBalances(ctx, &b.mu, b.bal)
}

// lostBank recomputes each debit from the original balance.
// A second debit of the same account replaces the first instead of stacking.
// One goroutine drives it, so the missing lock is the lost update and not a data race.
type lostBank struct {
	bal     []int64
	initial []int64
}

func newLostBank(n int, initial int64) *lostBank {
	bal := fillBalances(n, initial)
	return &lostBank{bal: bal, initial: cloneBalances(bal)}
}

func (b *lostBank) Transfer(ctx context.Context, from, to int, amount int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validAccounts(b.bal, from, to, amount); err != nil {
		return err
	}
	if b.initial[from] < amount {
		return ErrInsufficientFunds
	}
	b.bal[from] = b.initial[from] - amount
	b.bal[to] += amount
	return nil
}

func (b *lostBank) ReadAll(ctx context.Context) ([]int64, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return cloneBalances(b.bal), nil
}

var (
	_ Bank = (*memBank)(nil)
	_ Bank = (*tornBank)(nil)
	_ Bank = (*lostBank)(nil)
)

func TestMemBankInsufficientFundsUnchanged(t *testing.T) {
	b := newMemBank(2, 10)
	err := b.Transfer(context.Background(), 0, 1, 11)
	if !errors.Is(err, ErrInsufficientFunds) {
		t.Fatalf("transfer: %v", err)
	}
	got, err := b.ReadAll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !sameBalances(got, []int64{10, 10}) {
		t.Fatalf("balances %v", got)
	}
}
