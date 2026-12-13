package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/RomanKos20/kursva_svets/internal/booking"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	svc := booking.NewService(booking.NewMemoryStore(), nil)
	ts := httptest.NewServer(New(svc, Info{Version: "test", Commit: "abc1234", Environment: "test"}))
	t.Cleanup(ts.Close)
	return ts
}

func do(t *testing.T, method, url, body string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, string(b)
}

func TestHealthVersionAndUI(t *testing.T) {
	ts := newTestServer(t)
	for path, want := range map[string]string{"/healthz": `"ok"`, "/readyz": `"ready"`, "/version": `"abc1234"`, "/": "Бронювання"} {
		res, body := do(t, "GET", ts.URL+path, "")
		if res.StatusCode != 200 || !strings.Contains(body, want) {
			t.Errorf("GET %s = %d %q", path, res.StatusCode, body)
		}
	}
}

func TestBookingFlowAndErrors(t *testing.T) {
	ts := newTestServer(t)
	res, body := do(t, "POST", ts.URL+"/api/rooms", `{"name":"Зал Київ","floor":2,"capacity":10}`)
	if res.StatusCode != 201 || res.Header.Get("Location") != "/api/rooms/1" {
		t.Fatalf("create room: %d %s", res.StatusCode, body)
	}
	start := time.Now().UTC().Truncate(time.Hour).Add(24 * time.Hour)
	payload := func(s, e time.Time) string {
		b, _ := json.Marshal(map[string]any{"room_id": 1, "title": "Ретро", "organizer": "Мирослав", "start": s, "end": e})
		return string(b)
	}
	res, body = do(t, "POST", ts.URL+"/api/bookings", payload(start, start.Add(time.Hour)))
	if res.StatusCode != 201 {
		t.Fatalf("book: %d %s", res.StatusCode, body)
	}
	res, _ = do(t, "POST", ts.URL+"/api/bookings", payload(start.Add(30*time.Minute), start.Add(90*time.Minute)))
	if res.StatusCode != 409 {
		t.Fatalf("overlap must be 409, got %d", res.StatusCode)
	}
	res, body = do(t, "POST", ts.URL+"/api/bookings", payload(start, start.Add(5*time.Minute)))
	if res.StatusCode != 422 || !strings.Contains(body, "details") {
		t.Fatalf("too short must be 422, got %d %s", res.StatusCode, body)
	}
	res, _ = do(t, "POST", ts.URL+"/api/bookings", `{"room_id":1,"unknown":true}`)
	if res.StatusCode != 400 {
		t.Fatalf("unknown field must be 400, got %d", res.StatusCode)
	}
	res, body = do(t, "GET", ts.URL+"/api/bookings?date="+start.Format("2006-01-02")+"&room=1", "")
	if res.StatusCode != 200 || strings.Count(body, `"id"`) != 1 {
		t.Fatalf("schedule: %d %s", res.StatusCode, body)
	}
	res, _ = do(t, "GET", ts.URL+"/api/bookings?date=bad", "")
	if res.StatusCode != 400 {
		t.Fatalf("bad date must be 400, got %d", res.StatusCode)
	}
	res, _ = do(t, "DELETE", ts.URL+"/api/bookings/1", "")
	if res.StatusCode != 204 {
		t.Fatalf("cancel: %d", res.StatusCode)
	}
	res, _ = do(t, "GET", ts.URL+"/api/rooms/77", "")
	if res.StatusCode != 404 {
		t.Fatalf("unknown room must be 404, got %d", res.StatusCode)
	}
}

func TestMetrics(t *testing.T) {
	ts := newTestServer(t)
	do(t, "POST", ts.URL+"/api/rooms", `{"name":"Зал Львів","floor":1,"capacity":4}`)
	do(t, "GET", ts.URL+"/api/rooms/abc", "")
	_, body := do(t, "GET", ts.URL+"/metrics", "")
	for _, want := range []string{
		`roombook_http_requests_total{code="201",method="POST",route="POST /api/rooms"} 1`,
		`roombook_http_requests_total{code="400",method="GET",route="GET /api/rooms/{id}"} 1`,
		"roombook_rooms 1", "roombook_db_up 1", `roombook_build_info{commit="abc1234"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics: missing %q", want)
		}
	}
}
