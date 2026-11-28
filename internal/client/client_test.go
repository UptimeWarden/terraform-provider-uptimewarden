package client_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/uptimewarden/terraform-provider-uptimewarden/internal/client"
)

func TestGetMonitor_NotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"success":false,"error":{"code":"MONITOR_NOT_FOUND","message":"Monitor not found"}}`)
	}))
	defer srv.Close()

	_, err := client.New(srv.URL, "test-token").GetMonitor(context.Background(), "01HWTEST0000000000000009")
	if !client.IsNotFoundErr(err) {
		t.Errorf("IsNotFoundErr: want true; err=%v", err)
	}
}

func TestDeleteMonitor_AlreadyGone(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	err := client.New(srv.URL, "test-token").DeleteMonitor(context.Background(), "gone")
	if !client.IsNotFoundErr(err) {
		t.Errorf("IsNotFoundErr: want true; err=%v", err)
	}
}

func TestAPIError_NonEnvelopeBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"message":"Invalid token"}`)
	}))
	defer srv.Close()

	_, err := client.New(srv.URL, "bad-token").GetMonitor(context.Background(), "any")
	if err == nil || client.IsNotFoundErr(err) {
		t.Fatalf("want a non-404 error, got %v", err)
	}
	if got := err.Error(); got != "UptimeWarden API 401: Invalid token" {
		t.Errorf("message: %q", got)
	}
}

// The webhook config and status page routes answer {"error":"…","details":"…"}.
func TestAPIError_FlatErrorEnvelope(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":"Validation failed","details":"timeout must be between 1 and 300 seconds"}`)
	}))
	defer srv.Close()

	_, err := client.New(srv.URL, "t").GetWebhookConfig(context.Background(), "x")
	if got := err.Error(); got != "UptimeWarden API 400: Validation failed (timeout must be between 1 and 300 seconds)" {
		t.Errorf("message: %q", got)
	}
}

// PUT on on-call answers 204 with no body; the client reads the row back
// from the list.
func TestUpdateOnCallPolicy_NoContentReadsBack(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		fmt.Fprint(w, `[{"publicId":"P1","name":"renamed","repeatCount":2,"steps":[]}]`)
	}))
	defer srv.Close()

	p, err := client.New(srv.URL, "t").UpdateOnCallPolicy(context.Background(), "P1", client.OnCallPolicyRequest{Name: "renamed"})
	if err != nil || p.Name != "renamed" || p.RepeatCount != 2 {
		t.Fatalf("got %+v, %v", p, err)
	}
	if _, err := client.New(srv.URL, "t").GetOnCallPolicy(context.Background(), "P2"); !client.IsNotFoundErr(err) {
		t.Errorf("a policy missing from the list must be a 404, got %v", err)
	}
}
