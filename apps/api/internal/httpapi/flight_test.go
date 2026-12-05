package httpapi

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestFlightSharesOneCall(t *testing.T) {
	var f flight
	var calls atomic.Int32
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if v := f.do("k", func() any { calls.Add(1); time.Sleep(50 * time.Millisecond); return 7 }); v != 7 {
				t.Errorf("got %v", v)
			}
		}()
	}
	wg.Wait()
	if n := calls.Load(); n != 1 {
		t.Fatalf("%d calls", n)
	}
	if v := f.do("k", func() any { return 8 }); v != 8 {
		t.Fatalf("a finished key runs again: %v", v)
	}
}

func TestWordy(t *testing.T) {
	for q, want := range map[string]bool{"นวด": true, "o;f": true, "' or 1=1 --": false, "50%": false, "กาแฟ 2 แก้ว": true} {
		if got := wordy(q); got != want {
			t.Errorf("wordy(%q) = %v, want %v", q, got, want)
		}
	}
}
