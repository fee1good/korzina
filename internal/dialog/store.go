package dialog

import (
	"sync"
	"time"
)

const DefaultTTL = 24 * time.Hour

type entry struct {
	mu   sync.Mutex
	s    Session
	seen time.Time
}

type Store struct {
	mu    sync.Mutex
	ttl   time.Duration
	now   func() time.Time
	swept time.Time
	items map[int64]*entry
}

func NewStore(ttl time.Duration, now func() time.Time) *Store {
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	if now == nil {
		now = time.Now
	}
	return &Store{ttl: ttl, now: now, items: map[int64]*entry{}}
}

func (st *Store) Do(chat int64, fn func(Session) Session) {
	e := st.entry(chat)
	e.mu.Lock()
	for !st.current(chat, e) {
		e.mu.Unlock()
		e = st.entry(chat)
		e.mu.Lock()
	}
	defer e.mu.Unlock()
	now := st.now()
	if !e.seen.IsZero() && now.Sub(e.seen) > st.ttl {
		e.s = Session{}
	}
	e.s = fn(e.s)
	e.seen = now
}

func (st *Store) entry(chat int64) *entry {
	st.mu.Lock()
	defer st.mu.Unlock()
	if now := st.now(); now.Sub(st.swept) > st.ttl/24 {
		st.sweep(now)
		st.swept = now
	}
	e, ok := st.items[chat]
	if !ok {
		e = &entry{}
		st.items[chat] = e
	}
	return e
}

func (st *Store) current(chat int64, e *entry) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.items[chat] == e
}

func (st *Store) sweep(now time.Time) {
	for chat, e := range st.items {
		if !e.mu.TryLock() {
			continue
		}
		if !e.seen.IsZero() && now.Sub(e.seen) > st.ttl {
			delete(st.items, chat)
		}
		e.mu.Unlock()
	}
}

func (st *Store) Len() int {
	st.mu.Lock()
	defer st.mu.Unlock()
	return len(st.items)
}
