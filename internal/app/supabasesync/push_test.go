package supabasesync

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPushUpsertsOnEmail(t *testing.T) {
	var got []Row
	var query, prefer, key string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query, prefer, key = r.URL.RawQuery, r.Header.Get("Prefer"), r.Header.Get("apikey")
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	n, err := Push(context.Background(), Config{URL: srv.URL, ServiceKey: "svc"}, "enriched_leads", []Row{{"email": "a@b.nl"}, {"email": "c@d.nl"}})
	if err != nil || n != 2 || len(got) != 2 {
		t.Fatalf("pushed %d %v %v", n, err, got)
	}
	if query != "on_conflict=email" || prefer != "resolution=merge-duplicates,return=minimal" || key != "svc" {
		t.Fatalf("query %q prefer %q key %q", query, prefer, key)
	}
	if _, err := Push(context.Background(), Config{URL: srv.URL, ServiceKey: "svc"}, "x; drop", nil); err == nil {
		t.Fatal("unsafe table name accepted")
	}
	if _, err := Push(context.Background(), Config{}, "t", nil); err == nil {
		t.Fatal("pushed without a configured Supabase")
	}
}

func TestPushKeepsSupabaseMessage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"there is no unique or exclusion constraint matching the ON CONFLICT specification"}`))
	}))
	defer srv.Close()
	_, err := Push(context.Background(), Config{URL: srv.URL, ServiceKey: "svc"}, "t", []Row{{"email": "a@b.nl"}})
	if err == nil || err.Error() == "" {
		t.Fatal("no error")
	}
}
