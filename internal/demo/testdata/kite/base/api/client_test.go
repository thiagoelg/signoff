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
