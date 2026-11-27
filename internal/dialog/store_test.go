package dialog

import (
	"sync"
	"testing"
	"time"
)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func get(st *Store, chat int64) Session {
	var out Session
	st.Do(chat, func(s Session) Session {
		out = s
		return s
	})
	return out
}

func TestStoreKeepsSessionPerChat(t *testing.T) {
	clk := &clock{now: time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)}
	st := NewStore(time.Hour, clk.Now)
	st.Do(1, func(s Session) Session { s.Budget = 1000; return s })
	st.Do(2, func(s Session) Session { s.Budget = 2000; return s })
	if got := get(st, 1).Budget; got != 1000 {
		t.Errorf("chat 1 budget = %v", got)
	}
	if got := get(st, 2).Budget; got != 2000 {
		t.Errorf("chat 2 budget = %v", got)
	}
}

func TestStoreForgetsAfterTTL(t *testing.T) {
	clk := &clock{now: time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)}
	st := NewStore(24*time.Hour, clk.Now)
	st.Do(1, func(s Session) Session { s.Budget = 1000; return s })
	st.Do(2, func(s Session) Session { s.Budget = 2000; return s })

	clk.add(23 * time.Hour)
	if got := get(st, 1).Budget; got != 1000 {
		t.Errorf("before TTL budget = %v, want 1000", got)
	}
	clk.add(2 * time.Hour)
	if got := get(st, 1).Budget; got != 1000 {
		t.Errorf("TTL counts from the last message: budget = %v, want 1000", got)
	}
	clk.add(25 * time.Hour)
	if got := get(st, 1).Budget; got != 0 {
		t.Errorf("after TTL budget = %v, want 0", got)
	}
	if st.Len() != 1 {
		t.Errorf("store keeps %d chats, want only the active one", st.Len())
	}
}

func TestStoreResetsExpiredSessionBeforeSweep(t *testing.T) {
	clk := &clock{now: time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)}
	st := NewStore(24*time.Hour, clk.Now)
	st.Do(1, func(s Session) Session { s.Budget = 1000; return s })
	clk.add(23*time.Hour + 30*time.Minute)
	get(st, 2)
	clk.add(40 * time.Minute)
	if got := get(st, 1).Budget; got != 0 {
		t.Errorf("expired session budget = %v, want 0", got)
	}
}

func TestStoreSerializesOneChat(t *testing.T) {
	st := NewStore(0, nil)
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			st.Do(7, func(s Session) Session { s.Budget++; return s })
		})
	}
	wg.Wait()
	if got := get(st, 7).Budget; got != 50 {
		t.Errorf("budget = %v, want 50", got)
	}
}
