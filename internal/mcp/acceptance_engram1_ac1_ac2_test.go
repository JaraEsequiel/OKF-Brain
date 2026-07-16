package mcp

// Outer-loop acceptance suite for ENGRAM-1 ("Make observation type values
// discoverable to the LLM"), AC-1/AC-2 group. One test group per AC from the
// requirements digest (.dev-tools/requirements/NO-EPIC/ENGRAM-1.md), each
// with one sub-test per TC-n.m. This suite exercises the actual MCP tool
// surface (handleListTypes) end-to-end rather than the store layer in
// isolation — it is deliberately distinct from the plan's own store_test.go /
// mcp_test.go unit tests, which this suite does not duplicate.
//
// AC-3 lives in acceptance_engram1_ac3_test.go, kept separate because it
// depends only on mem_search's existing, unmodified handler and can compile
// independently of this group's dependency on the not-yet-built
// mem_list_types tool.
//
// Do not add production code here. This file is test-only.

import (
	"context"
	"testing"

	"github.com/Gentleman-Programming/engram/internal/store"
	mcppkg "github.com/mark3labs/mcp-go/mcp"
)

// ─── AC-1: a custom type appears in the discovered set for its own project ──

func TestAcceptance_AC1_CustomTypeAppearsInProjectScopedDiscovery(t *testing.T) {
	t.Run("TC-1.1: custom type is discoverable in its own project", func(t *testing.T) {
		s := newMCPTestStore(t)
		if err := s.CreateSession("acc-ac1-tc1-1", "engram", "/work/engram"); err != nil {
			t.Fatalf("CreateSession: %v", err)
		}
		if _, err := s.AddObservation(store.AddObservationParams{
			SessionID: "acc-ac1-tc1-1",
			Type:      "person",
			Title:     "profile",
			Content:   "content",
			Project:   "engram",
		}); err != nil {
			t.Fatalf("AddObservation: %v", err)
		}

		res, err := handleListTypes(s, MCPConfig{})(context.Background(), mcppkg.CallToolRequest{
			Params: mcppkg.CallToolParams{Arguments: map[string]any{"project": "engram"}},
		})
		if err != nil {
			t.Fatalf("handleListTypes: %v", err)
		}
		if res.IsError {
			t.Fatalf("expected success, got error result: %+v", res)
		}
		envelope := callResultJSON(t, res)
		types, ok := envelope["types"].([]any)
		if !ok {
			t.Fatalf("expected a types array in the envelope, got %v", envelope)
		}
		found := false
		for _, ty := range types {
			if ty.(string) == "person" {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected custom type %q (absent from either hardcoded hint list) to be discoverable, got %v", "person", types)
		}
	})

	t.Run("TC-1.2: discovery is isolated per project, not global", func(t *testing.T) {
		s := newMCPTestStore(t)
		if err := s.CreateSession("acc-ac1-tc1-2-home", "engram", "/work/engram"); err != nil {
			t.Fatalf("CreateSession (home project): %v", err)
		}
		if _, err := s.AddObservation(store.AddObservationParams{
			SessionID: "acc-ac1-tc1-2-home",
			Type:      "decision",
			Title:     "unrelated decision",
			Content:   "content",
			Project:   "engram",
		}); err != nil {
			t.Fatalf("AddObservation (home project, decision type): %v", err)
		}

		if err := s.CreateSession("acc-ac1-tc1-2-other", "other-project", "/work/other"); err != nil {
			t.Fatalf("CreateSession (other project): %v", err)
		}
		if _, err := s.AddObservation(store.AddObservationParams{
			SessionID: "acc-ac1-tc1-2-other",
			Type:      "person",
			Title:     "profile",
			Content:   "content",
			Project:   "other-project",
		}); err != nil {
			t.Fatalf("AddObservation (other project, person type): %v", err)
		}

		res, err := handleListTypes(s, MCPConfig{})(context.Background(), mcppkg.CallToolRequest{
			Params: mcppkg.CallToolParams{Arguments: map[string]any{"project": "engram"}},
		})
		if err != nil {
			t.Fatalf("handleListTypes: %v", err)
		}
		if res.IsError {
			t.Fatalf("expected success, got error result: %+v", res)
		}
		envelope := callResultJSON(t, res)
		types, _ := envelope["types"].([]any)
		for _, ty := range types {
			if ty.(string) == "person" {
				t.Fatalf("expected a type used only in a different project to stay isolated, got %v leaking \"person\" into project \"engram\"", types)
			}
		}
	})

	// D4 (design), folded into AC-1 per dispatch: personal scope is
	// cross-project, mirroring mem_search's existing REQ-391 behavior
	// (mcp.go:1001-1007). Not a separately-numbered AC/TC in the ticket, but
	// it is part of what "discovery" must mean for AC-1's own custom type
	// to actually be found when the caller queries with scope=personal.
	t.Run("D4: personal-scope discovery is cross-project (mirrors mem_search REQ-391)", func(t *testing.T) {
		s := newMCPTestStore(t)
		if err := s.CreateSession("acc-ac1-d4", "some-other-project", "/work/other"); err != nil {
			t.Fatalf("CreateSession: %v", err)
		}
		if _, err := s.AddObservation(store.AddObservationParams{
			SessionID: "acc-ac1-d4",
			Type:      "person",
			Title:     "profile",
			Content:   "content",
			Project:   "some-other-project",
			Scope:     "personal",
		}); err != nil {
			t.Fatalf("AddObservation: %v", err)
		}

		// No project override; cfg.DefaultProject resolves auto-detection to a
		// DIFFERENT project than "some-other-project" — the type must still
		// surface because scope=personal is cross-project by definition.
		res, err := handleListTypes(s, MCPConfig{DefaultProject: "unrelated-project"})(context.Background(), mcppkg.CallToolRequest{
			Params: mcppkg.CallToolParams{Arguments: map[string]any{"scope": "personal"}},
		})
		if err != nil {
			t.Fatalf("handleListTypes: %v", err)
		}
		if res.IsError {
			t.Fatalf("expected success, got error result: %+v", res)
		}
		envelope := callResultJSON(t, res)
		types, ok := envelope["types"].([]any)
		if !ok {
			t.Fatalf("expected a types array in the envelope, got %v", envelope)
		}
		found := false
		for _, ty := range types {
			if ty.(string) == "person" {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected personal-scope type from a different project to be visible cross-project, got %v", types)
		}
	})
}

// ─── AC-2: a project with no observations returns an empty set, not an error ─

func TestAcceptance_AC2_EmptyProjectReturnsEmptyDiscoveryNoError(t *testing.T) {
	t.Run("TC-2.1: empty project returns empty discovery, no error", func(t *testing.T) {
		s := newMCPTestStore(t)
		if err := s.CreateSession("acc-ac2-tc2-1", "empty-project", "/work/empty"); err != nil {
			t.Fatalf("CreateSession: %v", err)
		}

		res, err := handleListTypes(s, MCPConfig{})(context.Background(), mcppkg.CallToolRequest{
			Params: mcppkg.CallToolParams{Arguments: map[string]any{"project": "empty-project"}},
		})
		if err != nil {
			t.Fatalf("handleListTypes: %v", err)
		}
		if res.IsError {
			t.Fatalf("expected success (empty result, not an error) for a project with zero observations, got error result: %+v", res)
		}
		envelope := callResultJSON(t, res)
		types, ok := envelope["types"].([]any)
		if !ok {
			t.Fatalf("expected a types array (even if empty) in the envelope, got %v", envelope)
		}
		if len(types) != 0 {
			t.Fatalf("expected an empty result set for a project with zero observations, got %v", types)
		}
	})

	t.Run("TC-2.2: soft-deleted observations do not leak their type into discovery", func(t *testing.T) {
		s := newMCPTestStore(t)
		if err := s.CreateSession("acc-ac2-tc2-2", "engram", "/work/engram"); err != nil {
			t.Fatalf("CreateSession: %v", err)
		}
		obsID, err := s.AddObservation(store.AddObservationParams{
			SessionID: "acc-ac2-tc2-2",
			Type:      "person",
			Title:     "profile",
			Content:   "content",
			Project:   "engram",
		})
		if err != nil {
			t.Fatalf("AddObservation: %v", err)
		}
		if err := s.DeleteObservation(obsID, false); err != nil {
			t.Fatalf("DeleteObservation (soft-delete): %v", err)
		}

		res, err := handleListTypes(s, MCPConfig{})(context.Background(), mcppkg.CallToolRequest{
			Params: mcppkg.CallToolParams{Arguments: map[string]any{"project": "engram"}},
		})
		if err != nil {
			t.Fatalf("handleListTypes: %v", err)
		}
		if res.IsError {
			t.Fatalf("expected success, got error result: %+v", res)
		}
		envelope := callResultJSON(t, res)
		types, _ := envelope["types"].([]any)
		for _, ty := range types {
			if ty.(string) == "person" {
				t.Fatalf("expected a type whose only observations are soft-deleted to be excluded from discovery, got %v", types)
			}
		}
	})
}
