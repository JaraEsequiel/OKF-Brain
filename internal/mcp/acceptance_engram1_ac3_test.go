package mcp

// Outer-loop acceptance suite for ENGRAM-1, AC-3 group. Kept in its own file,
// separate from acceptance_engram1_ac1_ac2_test.go, because AC-3 is exercised
// entirely through mem_search's existing, unmodified handler (handleSearch) —
// it does not depend on the not-yet-built mem_list_types tool, so it can
// compile and run independently of the AC-1/AC-2 group.
//
// Do not add production code here. This file is test-only.

import (
	"context"
	"testing"
	"time"

	"github.com/Gentleman-Programming/engram/internal/store"
	mcppkg "github.com/mark3labs/mcp-go/mcp"
)

// ─── AC-3: filtering by a never-used type returns zero results, not an error ─
//
// Exercised through mem_search's existing handler (handleSearch), unmodified
// by this ticket (design D2: mem_search's own filter code path is never
// touched) — these confirm the AC end-to-end at the tool surface rather than
// re-testing store.Search's internals (already covered by the plan's own
// Task 3 store-layer tests).

func TestAcceptance_AC3_FilteringByNeverUsedTypeReturnsZeroResults(t *testing.T) {
	t.Run("AC-3: filtering by an unused type returns empty results, not an error", func(t *testing.T) {
		s := newMCPTestStore(t)
		if err := s.CreateSession("acc-ac3-tc3-1", "engram", "/work/engram"); err != nil {
			t.Fatalf("CreateSession: %v", err)
		}
		if _, err := s.AddObservation(store.AddObservationParams{
			SessionID: "acc-ac3-tc3-1",
			Type:      "decision",
			Title:     "database choice",
			Content:   "chose sqlite for the database migration",
			Project:   "engram",
		}); err != nil {
			t.Fatalf("AddObservation (decision type): %v", err)
		}
		if _, err := s.AddObservation(store.AddObservationParams{
			SessionID: "acc-ac3-tc3-1",
			Type:      "bugfix",
			Title:     "database timeout",
			Content:   "fixed a database connection timeout",
			Project:   "engram",
		}); err != nil {
			t.Fatalf("AddObservation (bugfix type): %v", err)
		}

		search := handleSearch(s, MCPConfig{}, NewSessionActivity(10*time.Minute))
		res, err := search(context.Background(), mcppkg.CallToolRequest{
			Params: mcppkg.CallToolParams{Arguments: map[string]any{
				"query":   "database",
				"type":    "person",
				"project": "engram",
			}},
		})
		if err != nil {
			t.Fatalf("handleSearch: %v", err)
		}
		if res.IsError {
			t.Fatalf("expected a normal success response (zero results, not an error) for an unused type filter, got error result: %+v", res)
		}
		envelope := callResultJSON(t, res)
		if results, ok := envelope["results"].([]any); ok && len(results) != 0 {
			t.Fatalf("expected zero results for a type filter never used in this project, got %v", results)
		}
	})

	t.Run("AC-3: existing type-filter behavior is unchanged for in-use types", func(t *testing.T) {
		s := newMCPTestStore(t)
		if err := s.CreateSession("acc-ac3-tc3-2", "engram", "/work/engram"); err != nil {
			t.Fatalf("CreateSession: %v", err)
		}
		if _, err := s.AddObservation(store.AddObservationParams{
			SessionID: "acc-ac3-tc3-2",
			Type:      "decision",
			Title:     "database choice",
			Content:   "chose sqlite for the database migration",
			Project:   "engram",
		}); err != nil {
			t.Fatalf("AddObservation (decision type): %v", err)
		}
		if _, err := s.AddObservation(store.AddObservationParams{
			SessionID: "acc-ac3-tc3-2",
			Type:      "bugfix",
			Title:     "database timeout",
			Content:   "fixed a database connection timeout",
			Project:   "engram",
		}); err != nil {
			t.Fatalf("AddObservation (bugfix type): %v", err)
		}

		search := handleSearch(s, MCPConfig{}, NewSessionActivity(10*time.Minute))
		res, err := search(context.Background(), mcppkg.CallToolRequest{
			Params: mcppkg.CallToolParams{Arguments: map[string]any{
				"query":   "database",
				"type":    "decision",
				"project": "engram",
			}},
		})
		if err != nil {
			t.Fatalf("handleSearch: %v", err)
		}
		if res.IsError {
			t.Fatalf("expected success, got error result: %+v", res)
		}
		envelope := callResultJSON(t, res)
		results, ok := envelope["results"].([]any)
		if !ok || len(results) != 1 {
			t.Fatalf("expected exactly one result for an in-use type filter, got %v", envelope)
		}
		entry, ok := results[0].(map[string]any)
		if !ok || entry["type"] != "decision" {
			t.Fatalf("expected the single result to keep type %q unchanged, got %v", "decision", results[0])
		}
	})
}
