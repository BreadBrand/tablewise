package household

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"tablewise/backend/internal/auth"
)

var testJWTSecret = []byte("test-secret")

func newTestHandler(t *testing.T) (*Handler, *Service, uuid.UUID) {
	pool := testPool(t)
	svc := NewService(pool)
	userID, _ := createTestUser(t, pool)
	return NewHandler(svc), svc, userID
}

func withUser(req *http.Request, userID uuid.UUID) *http.Request {
	token, err := auth.GenerateAccessToken(testJWTSecret, userID, 15*time.Minute)
	if err != nil {
		panic(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)

	var captured *http.Request
	auth.RequireAuth(testJWTSecret)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = r
	})).ServeHTTP(httptest.NewRecorder(), req)
	return captured
}

func TestHandler_MembersReturnsCurrentHouseholdMembers(t *testing.T) {
	pool := testPool(t)
	svc := NewService(pool)
	h := NewHandler(svc)
	userID, email := createTestUser(t, pool)

	req := withUser(httptest.NewRequest(http.MethodGet, "/api/v1/household", nil), userID)
	rec := httptest.NewRecorder()

	h.Members(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Members []struct {
			Email string `json:"email"`
		} `json:"members"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if len(body.Members) != 1 || body.Members[0].Email != email {
		t.Errorf("Members = %+v, want just %q", body.Members, email)
	}
}

func TestHandler_SendInviteValidationError(t *testing.T) {
	h, _, userID := newTestHandler(t)

	body, _ := json.Marshal(map[string]string{"email": "nobody-here@example.com"})
	req := withUser(httptest.NewRequest(http.MethodPost, "/api/v1/household/invites", bytes.NewReader(body)), userID)
	rec := httptest.NewRecorder()

	h.SendInvite(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body = %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_SendInviteCreatesInvite(t *testing.T) {
	h, svc, userID := newTestHandler(t)
	_, invitedEmail := createTestUser(t, svc.pool)

	body, _ := json.Marshal(map[string]string{"email": invitedEmail})
	req := withUser(httptest.NewRequest(http.MethodPost, "/api/v1/household/invites", bytes.NewReader(body)), userID)
	rec := httptest.NewRecorder()

	h.SendInvite(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body = %s", rec.Code, rec.Body.String())
	}
	var resp inviteResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if resp.InvitedEmail != invitedEmail || resp.Status != "pending" {
		t.Errorf("response = %+v, want invitedEmail=%q status=pending", resp, invitedEmail)
	}
}

func TestHandler_ListInvitesSplitsSentAndReceived(t *testing.T) {
	h, svc, userID := newTestHandler(t)
	_, invitedEmail := createTestUser(t, svc.pool)
	if _, err := svc.Invite(context.Background(), userID, invitedEmail); err != nil {
		t.Fatalf("seeding invite: %v", err)
	}

	req := withUser(httptest.NewRequest(http.MethodGet, "/api/v1/household/invites", nil), userID)
	rec := httptest.NewRecorder()

	h.ListInvites(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Sent     []inviteResponse `json:"sent"`
		Received []inviteResponse `json:"received"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if len(body.Sent) != 1 || len(body.Received) != 0 {
		t.Errorf("body = %+v, want 1 sent, 0 received", body)
	}
}

func TestHandler_AcceptMovesUserIntoHousehold(t *testing.T) {
	h, svc, userID := newTestHandler(t)
	invitedID, invitedEmail := createTestUser(t, svc.pool)
	invite, err := svc.Invite(context.Background(), userID, invitedEmail)
	if err != nil {
		t.Fatalf("seeding invite: %v", err)
	}

	req := withUser(httptest.NewRequest(http.MethodPost, "/api/v1/household/invites/"+invite.ID.String()+"/accept", nil), invitedID)
	req.SetPathValue("id", invite.ID.String())
	rec := httptest.NewRecorder()

	h.Accept(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	var resp inviteResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if resp.Status != "accepted" {
		t.Errorf("Status = %q, want accepted", resp.Status)
	}
}

func TestHandler_DeclineReturnsNoContent(t *testing.T) {
	h, svc, userID := newTestHandler(t)
	invitedID, invitedEmail := createTestUser(t, svc.pool)
	invite, err := svc.Invite(context.Background(), userID, invitedEmail)
	if err != nil {
		t.Fatalf("seeding invite: %v", err)
	}

	req := withUser(httptest.NewRequest(http.MethodPost, "/api/v1/household/invites/"+invite.ID.String()+"/decline", nil), invitedID)
	req.SetPathValue("id", invite.ID.String())
	rec := httptest.NewRecorder()

	h.Decline(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body = %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_CancelReturnsNoContent(t *testing.T) {
	h, svc, userID := newTestHandler(t)
	_, invitedEmail := createTestUser(t, svc.pool)
	invite, err := svc.Invite(context.Background(), userID, invitedEmail)
	if err != nil {
		t.Fatalf("seeding invite: %v", err)
	}

	req := withUser(httptest.NewRequest(http.MethodDelete, "/api/v1/household/invites/"+invite.ID.String(), nil), userID)
	req.SetPathValue("id", invite.ID.String())
	rec := httptest.NewRecorder()

	h.Cancel(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body = %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_LeaveReturnsNoContent(t *testing.T) {
	h, _, userID := newTestHandler(t)

	req := withUser(httptest.NewRequest(http.MethodPost, "/api/v1/household/leave", nil), userID)
	rec := httptest.NewRecorder()

	h.Leave(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body = %s", rec.Code, rec.Body.String())
	}
}

func TestHandler_MembersUnauthenticatedReturns401(t *testing.T) {
	h, _, _ := newTestHandler(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/household", nil)
	rec := httptest.NewRecorder()

	h.Members(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401; body = %s", rec.Code, rec.Body.String())
	}
}
