package events

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tablewise/backend/internal/auth"
)

type fakeResolver struct{ households map[uuid.UUID]uuid.UUID }

func (f fakeResolver) HouseholdIDForUser(_ context.Context, userID uuid.UUID) (uuid.UUID, error) {
	household, ok := f.households[userID]
	if !ok {
		return uuid.Nil, errors.New("no household")
	}
	return household, nil
}

func quietConfig() Config {
	return Config{HeartbeatInterval: time.Hour, MaxLifetime: time.Hour, WriteTimeout: 5 * time.Second}
}

type sseEvent struct{ name, data string }

func readEvent(t *testing.T, r *bufio.Reader) sseEvent {
	t.Helper()
	var ev sseEvent
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("reading stream: %v", err)
		}
		line = strings.TrimRight(line, "\r\n")
		switch {
		case line == "":
			if ev.name != "" {
				return ev
			}
		case strings.HasPrefix(line, "event: "):
			ev.name = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			ev.data = strings.TrimPrefix(line, "data: ")
		}
	}
}

type streamFixture struct {
	srv         *httptest.Server
	hub         *Hub
	tickets     *TicketStore
	userID      uuid.UUID
	householdID uuid.UUID
}

func newStreamFixture(t *testing.T, cfg Config) *streamFixture {
	t.Helper()
	hub := NewHub()
	tickets := NewTicketStore(30 * time.Second)
	userID, householdID := uuid.New(), uuid.New()
	h := NewHandler(hub, tickets, fakeResolver{households: map[uuid.UUID]uuid.UUID{userID: householdID}}, cfg)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/events", h.Stream)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &streamFixture{srv: srv, hub: hub, tickets: tickets, userID: userID, householdID: householdID}
}

// connect opens a stream with a fresh ticket and returns a reader over it.
func (f *streamFixture) connect(t *testing.T) *bufio.Reader {
	t.Helper()
	ticket, err := f.tickets.Issue(f.userID)
	if err != nil {
		t.Fatalf("issuing ticket: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, f.srv.URL+"/api/v1/events?ticket="+ticket, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatalf("opening stream: %v", err)
	}
	// Registered after srv.Close, so it runs first and unblocks the handler.
	t.Cleanup(func() { cancel(); resp.Body.Close() })
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type = %q, want text/event-stream", ct)
	}
	return bufio.NewReader(resp.Body)
}

func TestStream_RejectsAnInvalidTicket(t *testing.T) {
	f := newStreamFixture(t, quietConfig())
	resp, err := http.Get(f.srv.URL + "/api/v1/events?ticket=nope")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", resp.StatusCode)
	}
}

func TestStream_TicketIsSingleUse(t *testing.T) {
	f := newStreamFixture(t, quietConfig())
	ticket, _ := f.tickets.Issue(f.userID)

	first, err := http.Get(f.srv.URL + "/api/v1/events?ticket=" + ticket)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Body.Close()
	if first.StatusCode != http.StatusOK {
		t.Fatalf("first use status = %d, want 200", first.StatusCode)
	}

	second, err := http.Get(f.srv.URL + "/api/v1/events?ticket=" + ticket)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Body.Close()
	if second.StatusCode != http.StatusUnauthorized {
		t.Errorf("second use status = %d, want 401", second.StatusCode)
	}
}

func TestStream_DeliversEventsPublishedToTheUsersHousehold(t *testing.T) {
	f := newStreamFixture(t, quietConfig())
	r := f.connect(t)

	if ev := readEvent(t, r); ev.name != "ping" {
		t.Fatalf("first event = %q, want an initial ping so the client sees the stream open", ev.name)
	}

	plan := uuid.New()
	f.hub.Publish(f.householdID, Event{Type: TypeGroceryListChanged, PlanID: plan, Origin: "tab-9"})

	ev := readEvent(t, r)
	if ev.name != TypeGroceryListChanged {
		t.Fatalf("event name = %q, want %q", ev.name, TypeGroceryListChanged)
	}
	var data struct {
		PlanID string `json:"planId"`
		Origin string `json:"origin"`
	}
	if err := json.Unmarshal([]byte(ev.data), &data); err != nil {
		t.Fatalf("data %q is not JSON: %v", ev.data, err)
	}
	if data.PlanID != plan.String() || data.Origin != "tab-9" {
		t.Errorf("data = %+v, want planId %v and origin tab-9", data, plan)
	}
}

func TestStream_DoesNotDeliverOtherHouseholdsEvents(t *testing.T) {
	f := newStreamFixture(t, quietConfig())
	r := f.connect(t)
	readEvent(t, r) // initial ping

	f.hub.Publish(uuid.New(), Event{Type: TypeGroceryListChanged, PlanID: uuid.New()}) // someone else's household
	mine := uuid.New()
	f.hub.Publish(f.householdID, Event{Type: TypeGroceryListChanged, PlanID: mine})

	ev := readEvent(t, r)
	if !strings.Contains(ev.data, mine.String()) {
		t.Errorf("first event after the ping = %+v, want the one for this household's plan %v", ev, mine)
	}
}

func TestStream_SendsHeartbeats(t *testing.T) {
	cfg := quietConfig()
	cfg.HeartbeatInterval = 20 * time.Millisecond
	f := newStreamFixture(t, cfg)
	r := f.connect(t)

	for i := 0; i < 3; i++ { // the initial ping plus two interval pings
		if ev := readEvent(t, r); ev.name != "ping" {
			t.Fatalf("event %d = %q, want ping", i, ev.name)
		}
	}
}

func awaitEOF(t *testing.T, r *bufio.Reader) {
	t.Helper()
	for {
		if _, err := r.ReadString('\n'); err != nil {
			if !errors.Is(err, io.EOF) {
				t.Fatalf("stream ended with %v, want a clean EOF", err)
			}
			return
		}
	}
}

func TestStream_ClosesAtMaxLifetime(t *testing.T) {
	cfg := quietConfig()
	cfg.MaxLifetime = 50 * time.Millisecond
	f := newStreamFixture(t, cfg)
	r := f.connect(t)
	awaitEOF(t, r)
}

func TestStream_ClosesWhenTheUserIsDisconnected(t *testing.T) {
	f := newStreamFixture(t, quietConfig())
	r := f.connect(t)
	readEvent(t, r) // initial ping

	f.hub.DisconnectUser(f.userID)
	awaitEOF(t, r)
}

func TestTicket_IssuesATicketRedeemableForTheAuthenticatedUser(t *testing.T) {
	secret := []byte("test-secret")
	tickets := NewTicketStore(30 * time.Second)
	h := NewHandler(NewHub(), tickets, fakeResolver{}, quietConfig())
	mux := http.NewServeMux()
	mux.Handle("POST /api/v1/events/ticket", auth.RequireAuth(secret)(http.HandlerFunc(h.Ticket)))

	userID := uuid.New()
	token, err := auth.GenerateAccessToken(secret, userID, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/events/ticket", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body struct {
		Ticket string `json:"ticket"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Ticket == "" {
		t.Fatalf("body = %q, want {\"ticket\": ...}", rec.Body.String())
	}
	if got, ok := tickets.Redeem(body.Ticket); !ok || got != userID {
		t.Errorf("Redeem = %v, %v; want %v, true", got, ok, userID)
	}
}

func TestTicket_RequiresAuthentication(t *testing.T) {
	h := NewHandler(NewHub(), NewTicketStore(30*time.Second), fakeResolver{}, quietConfig())
	mux := http.NewServeMux()
	mux.Handle("POST /api/v1/events/ticket", auth.RequireAuth([]byte("test-secret"))(http.HandlerFunc(h.Ticket)))

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/events/ticket", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}
