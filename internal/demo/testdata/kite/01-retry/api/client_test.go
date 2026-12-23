package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"id":"ams","name":"Amsterdam","wind":12.5}`))
	}))
	defer srv.Close()

	s, err := New(srv.URL, "token").Station("ams")
	if err != nil {
		t.Fatal(err)
	}
	if s.Name != "Amsterdam" {
		t.Errorf("got %q", s.Name)
	}
}

func TestStationRetries(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte(`{"id":"ams","name":"Amsterdam"}`))
	}))
	defer srv.Close()

	if _, err := New(srv.URL, "token").Station("ams"); err != nil {
		t.Fatal(err)
	}
	if calls != 3 {
		t.Errorf("got %d calls, want 3", calls)
	}
}
