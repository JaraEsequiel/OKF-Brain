//go:build e2e

package server

import (
	"net/http"
	"testing"
	"time"

	"github.com/Gentleman-Programming/engram/internal/store"
)

// ENGRAM-5 outer-loop acceptance suite.
//
// This suite is the human-facing confirmation that AC-1 through AC-4 (see
// .dev-tools/requirements/NO-EPIC/ENGRAM-5.md) hold end-to-end over the real
// HTTP contract (POST /sessions/{id}/end + GET /sessions/{id}). It is
// intentionally distinct from — not a copy of — the store-level unit tests
// and the single combined HTTP test the plan's own Task 1/Task 2 TDD steps
// already prescribe: every case here uses its own session ids, is organized
// as one subtest per TC-n.m, and adds HTTP-level coverage for AC-2 and AC-3
// that the plan's own e2e step never exercises at all.

// endSessionViaHTTP posts to /sessions/{id}/end and returns the raw response
// so callers can assert on status code before optionally following up with a
// GET (some TCs, notably TC-2.2, never reach a GET at all).
func endSessionViaHTTP(t *testing.T, client *http.Client, baseURL, sessionID string, body map[string]any) *http.Response {
	t.Helper()
	return postJSON(t, client, baseURL+"/sessions/"+sessionID+"/end", body)
}

// fetchSessionSummary GETs the session and returns its summary field,
// failing the test if the session cannot be fetched.
func fetchSessionSummary(t *testing.T, client *http.Client, baseURL, sessionID string) *string {
	t.Helper()
	resp, err := client.Get(baseURL + "/sessions/" + sessionID)
	if err != nil {
		t.Fatalf("get session %s: %v", sessionID, err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		t.Fatalf("get session %s: expected 200, got %d", sessionID, resp.StatusCode)
	}
	out := decodeJSON[struct {
		Summary *string `json:"summary"`
	}](t, resp)
	return out.Summary
}

func TestAC1SessionEndsWithoutExplicitSummaryBackfillsFromObservation(t *testing.T) {
	s, ts := newE2EServer(t)
	client := ts.Client()

	t.Run("TC-1.1: session_summary observation backfills sessions.summary", func(t *testing.T) {
		sessionID := "ac1-tc1-1-positive"
		if err := s.CreateSession(sessionID, "engram", "/tmp/engram"); err != nil {
			t.Fatalf("create session: %v", err)
		}
		if _, err := s.AddObservation(store.AddObservationParams{
			SessionID: sessionID,
			Type:      "session_summary",
			Title:     "Session summary: engram",
			Content:   "outer-loop: backfilled from session_summary observation",
			Project:   "engram",
		}); err != nil {
			t.Fatalf("add session_summary observation: %v", err)
		}

		resp := endSessionViaHTTP(t, client, ts.URL, sessionID, map[string]any{})
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 ending session, got %d", resp.StatusCode)
		}

		summary := fetchSessionSummary(t, client, ts.URL, sessionID)
		if summary == nil || *summary != "outer-loop: backfilled from session_summary observation" {
			t.Fatalf("expected backfilled summary over HTTP, got %+v", summary)
		}
	})

	t.Run("TC-1.2: non-session_summary observations are not used as a backfill source", func(t *testing.T) {
		sessionID := "ac1-tc1-2-negative"
		if err := s.CreateSession(sessionID, "engram", "/tmp/engram"); err != nil {
			t.Fatalf("create session: %v", err)
		}
		if _, err := s.AddObservation(store.AddObservationParams{
			SessionID: sessionID,
			Type:      "decision",
			Title:     "unrelated decision",
			Content:   "not a session summary",
			Project:   "engram",
		}); err != nil {
			t.Fatalf("add decision observation: %v", err)
		}
		if _, err := s.AddObservation(store.AddObservationParams{
			SessionID: sessionID,
			Type:      "bugfix",
			Title:     "unrelated bugfix",
			Content:   "also not a session summary",
			Project:   "engram",
		}); err != nil {
			t.Fatalf("add bugfix observation: %v", err)
		}

		resp := endSessionViaHTTP(t, client, ts.URL, sessionID, map[string]any{})
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 ending session, got %d", resp.StatusCode)
		}

		summary := fetchSessionSummary(t, client, ts.URL, sessionID)
		if summary != nil {
			t.Fatalf("expected NULL summary (no session_summary observation present), got %q", *summary)
		}
	})
}

func TestAC2NoSessionSummaryObservationStaysNullNoError(t *testing.T) {
	s, ts := newE2EServer(t)
	client := ts.Client()

	t.Run("TC-2.1: session with no observations ends without error or fabricated summary", func(t *testing.T) {
		sessionID := "ac2-tc2-1-no-observations"
		if err := s.CreateSession(sessionID, "engram", "/tmp/engram"); err != nil {
			t.Fatalf("create session: %v", err)
		}

		resp := endSessionViaHTTP(t, client, ts.URL, sessionID, map[string]any{})
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 ending session with no observations, got %d", resp.StatusCode)
		}

		summary := fetchSessionSummary(t, client, ts.URL, sessionID)
		if summary != nil {
			t.Fatalf("expected NULL summary (zero observations, nothing to fabricate), got %q", *summary)
		}
	})

	t.Run("TC-2.2: ending a non-existent session stays a silent no-op", func(t *testing.T) {
		resp := endSessionViaHTTP(t, client, ts.URL, "does-not-exist-in-sessions", map[string]any{})
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected the existing no-op behavior (200), got %d", resp.StatusCode)
		}
		body := decodeJSON[struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		}](t, resp)
		if body.Status != "completed" {
			t.Fatalf("expected no-op success response, got %+v", body)
		}

		getResp, err := client.Get(ts.URL + "/sessions/does-not-exist-in-sessions")
		if err != nil {
			t.Fatalf("get nonexistent session: %v", err)
		}
		defer getResp.Body.Close()
		if getResp.StatusCode != http.StatusNotFound {
			t.Fatalf("expected the backfill lookup to not fabricate a session row (404), got %d", getResp.StatusCode)
		}
	})
}

func TestAC3MostRecentSessionSummaryObservationWins(t *testing.T) {
	s, ts := newE2EServer(t)
	client := ts.Client()

	t.Run("TC-3.1: sessions.summary reflects the most recent session_summary observation", func(t *testing.T) {
		sessionID := "ac3-tc3-1-latest-wins"
		if err := s.CreateSession(sessionID, "engram", "/tmp/engram"); err != nil {
			t.Fatalf("create session: %v", err)
		}
		if _, err := s.AddObservation(store.AddObservationParams{
			SessionID: sessionID,
			Type:      "session_summary",
			Title:     "Session summary: engram",
			Content:   "outer-loop: earlier summary",
			Project:   "engram",
		}); err != nil {
			t.Fatalf("add first session_summary observation: %v", err)
		}

		// Cross a wall-clock second boundary so the two observations get
		// genuinely distinct created_at values, proving the ordering itself
		// (not an incidental id tie-break) is what selects the later one.
		time.Sleep(1100 * time.Millisecond)

		if _, err := s.AddObservation(store.AddObservationParams{
			SessionID: sessionID,
			Type:      "session_summary",
			Title:     "Session summary: engram",
			Content:   "outer-loop: later summary",
			Project:   "engram",
		}); err != nil {
			t.Fatalf("add second session_summary observation: %v", err)
		}

		resp := endSessionViaHTTP(t, client, ts.URL, sessionID, map[string]any{})
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 ending session, got %d", resp.StatusCode)
		}

		summary := fetchSessionSummary(t, client, ts.URL, sessionID)
		if summary == nil || *summary != "outer-loop: later summary" {
			t.Fatalf("expected the most recent observation by created_at to win, got %+v", summary)
		}
	})

	t.Run("TC-3.2: tie-break on identical created_at is deterministic", func(t *testing.T) {
		sessionID := "ac3-tc3-2-tiebreak"
		if err := s.CreateSession(sessionID, "engram", "/tmp/engram"); err != nil {
			t.Fatalf("create session: %v", err)
		}
		// Deliberately no sleep between these two inserts: back-to-back
		// AddObservation calls commonly land within the same second-resolution
		// created_at, which is exactly the collision this case guards against —
		// resolution must fall back to id DESC, not be flaky.
		if _, err := s.AddObservation(store.AddObservationParams{
			SessionID: sessionID,
			Type:      "session_summary",
			Title:     "Session summary: engram",
			Content:   "outer-loop: earlier by insert order",
			Project:   "engram",
		}); err != nil {
			t.Fatalf("add first session_summary observation: %v", err)
		}
		if _, err := s.AddObservation(store.AddObservationParams{
			SessionID: sessionID,
			Type:      "session_summary",
			Title:     "Session summary: engram",
			Content:   "outer-loop: later by insert order",
			Project:   "engram",
		}); err != nil {
			t.Fatalf("add second session_summary observation: %v", err)
		}

		resp := endSessionViaHTTP(t, client, ts.URL, sessionID, map[string]any{})
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 ending session, got %d", resp.StatusCode)
		}

		summary := fetchSessionSummary(t, client, ts.URL, sessionID)
		if summary == nil || *summary != "outer-loop: later by insert order" {
			t.Fatalf("expected id-DESC tie-break to deterministically pick the later insert, got %+v", summary)
		}
	})
}

func TestAC4ExplicitSummaryTakesPrecedenceOverBackfill(t *testing.T) {
	s, ts := newE2EServer(t)
	client := ts.Client()

	t.Run("TC-4.1: explicit summary in the request body is not overwritten by backfill", func(t *testing.T) {
		sessionID := "ac4-tc4-1-explicit-wins"
		if err := s.CreateSession(sessionID, "engram", "/tmp/engram"); err != nil {
			t.Fatalf("create session: %v", err)
		}
		if _, err := s.AddObservation(store.AddObservationParams{
			SessionID: sessionID,
			Type:      "session_summary",
			Title:     "Session summary: engram",
			Content:   "outer-loop: observation content, must be ignored",
			Project:   "engram",
		}); err != nil {
			t.Fatalf("add session_summary observation: %v", err)
		}

		resp := endSessionViaHTTP(t, client, ts.URL, sessionID, map[string]any{"summary": "outer-loop: explicit summary wins"})
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 ending session, got %d", resp.StatusCode)
		}

		summary := fetchSessionSummary(t, client, ts.URL, sessionID)
		if summary == nil || *summary != "outer-loop: explicit summary wins" {
			t.Fatalf("expected the explicit request-body summary to win over the observation, got %+v", summary)
		}
	})

	t.Run("TC-4.2: whitespace-only summary is treated as absent, not explicit", func(t *testing.T) {
		sessionID := "ac4-tc4-2-whitespace-not-explicit"
		if err := s.CreateSession(sessionID, "engram", "/tmp/engram"); err != nil {
			t.Fatalf("create session: %v", err)
		}
		if _, err := s.AddObservation(store.AddObservationParams{
			SessionID: sessionID,
			Type:      "session_summary",
			Title:     "Session summary: engram",
			Content:   "outer-loop: backfilled despite whitespace-only explicit body",
			Project:   "engram",
		}); err != nil {
			t.Fatalf("add session_summary observation: %v", err)
		}

		resp := endSessionViaHTTP(t, client, ts.URL, sessionID, map[string]any{"summary": "   "})
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 ending session, got %d", resp.StatusCode)
		}

		summary := fetchSessionSummary(t, client, ts.URL, sessionID)
		if summary == nil || *summary != "outer-loop: backfilled despite whitespace-only explicit body" {
			t.Fatalf("expected whitespace-only summary to be treated as absent and trigger backfill, got %+v", summary)
		}
	})
}
