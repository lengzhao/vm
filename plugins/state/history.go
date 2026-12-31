package state

import (
	"container/list"
	"context"
	"fmt"

	capstate "github.com/lengzhao/vm/cap/state"
)

// history is accessed under MVCC.mu. Snapshots keep their value generation,
// but validation only needs the latest write after each snapshot's start.
// Both lists are ordered by epoch. A hot key occupies exactly one change node.
type history struct {
	epoch   uint64
	readers list.List // uint64 start epochs, including snapshots with no reads yet
	changes list.List // *change
	latest  map[capstate.StateKey]*list.Element
}
type change struct {
	key   capstate.StateKey
	epoch uint64
}

func (h *history) changedAfter(k capstate.StateKey, reader *list.Element) bool {
	e := h.latest[k]
	return e != nil && e.Value.(*change).epoch > reader.Value.(uint64)
}

// Allocate new nodes before durable publication. They are invisible while
// the store is locked and are removed again if the commit fails.
func (h *history) reserve(ctx context.Context, writes map[capstate.StateKey]capstate.StateWrite) error {
	if h.readers.Len() < 2 || len(writes) == 0 {
		return nil
	}
	if h.epoch == ^uint64(0) {
		return fmt.Errorf("MVCC epoch exhausted")
	}
	if h.latest == nil {
		h.latest = make(map[capstate.StateKey]*list.Element)
	}
	for k := range writes {
		if err := ctx.Err(); err != nil {
			return err
		}
		if h.latest[k] == nil {
			h.latest[k] = h.changes.PushBack(&change{key: k})
		}
	}
	return nil
}
func (h *history) abort() {
	for e := h.changes.Back(); e != nil; e = h.changes.Back() {
		c := e.Value.(*change)
		if c.epoch != 0 {
			break
		}
		delete(h.latest, c.key)
		h.changes.Remove(e)
	}
}
func (h *history) publish(writes map[capstate.StateKey]capstate.StateWrite) {
	if h.readers.Len() < 2 || len(writes) == 0 {
		return
	}
	h.epoch++
	for k := range writes {
		e := h.latest[k]
		e.Value.(*change).epoch = h.epoch
		h.changes.MoveToBack(e)
	}
}
func (h *history) release(reader *list.Element) {
	h.readers.Remove(reader)
	if h.readers.Len() == 0 {
		*h = history{}
		return
	}
	oldest := h.readers.Front().Value.(uint64)
	for e := h.changes.Front(); e != nil; e = h.changes.Front() {
		c := e.Value.(*change)
		if c.epoch > oldest {
			break
		}
		delete(h.latest, c.key)
		h.changes.Remove(e)
	}
	if len(h.latest) == 0 {
		h.latest = nil
	}
}
