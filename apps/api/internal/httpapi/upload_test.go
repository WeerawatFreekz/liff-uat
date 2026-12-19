package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestUploadLetsAFewInAtATime(t *testing.T) {
	defer func(d time.Duration) { uploadWait = d }(uploadWait)
	uploadWait = 20 * time.Millisecond
	inside, leave := make(chan bool), make(chan bool)
	h := (&Server{}).upload(func(http.ResponseWriter, *http.Request) { inside <- true; <-leave })
	call := func() int {
		w := httptest.NewRecorder()
		h(w, httptest.NewRequest("POST", "/", nil))
		return w.Code
	}
	done := make(chan int, cap(uploads))
	for range cap(uploads) {
		go func() { done <- call() }()
		<-inside
	}
	if got := call(); got != http.StatusServiceUnavailable {
		t.Fatalf("one too many: %d", got)
	}
	for range cap(uploads) {
		leave <- true
		if got := <-done; got != http.StatusOK {
			t.Fatalf("let in: %d", got)
		}
	}
	if len(uploads) != 0 {
		t.Fatal("a place was not given back")
	}
}
