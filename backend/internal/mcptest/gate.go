package mcptest

import (
	"context"
	"sync"
)

// Gate pauses one operation phase until Release or cancellation. Create gates
// with NewGate and do not copy them; nil gates let a phase proceed immediately.
type Gate struct {
	entered chan struct{}
	release chan struct{}
	enter   sync.Once
	once    sync.Once
}

func NewGate() *Gate { return &Gate{entered: make(chan struct{}), release: make(chan struct{})} }

func (g *Gate) WaitEntered(ctx context.Context) error {
	select {
	case <-g.entered:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (g *Gate) Release() { g.once.Do(func() { close(g.release) }) }

func (g *Gate) wait(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if g == nil {
		return nil
	}
	g.enter.Do(func() { close(g.entered) })
	select {
	case <-g.release:
		return ctx.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}
