package transport

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBuildApprovalCard(t *testing.T) {
	card := ApprovalCard{
		SessionID:  "sess-abc",
		MsgID:      "msg-123",
		Content:    "rm -rf /",
		ApprovalID: "appr-456",
	}
	result := buildApprovalCard(card)
	if result == "" {
		t.Fatal("expected non-empty card JSON")
	}

	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(result), &payload); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}

	schema, ok := payload["schema"].(string)
	if !ok || schema != "2.0" {
		t.Errorf("unexpected schema: %v", schema)
	}

	header, ok := payload["header"].(map[string]interface{})
	if !ok {
		t.Fatal("expected header object")
	}

	template, ok := header["template"].(string)
	if !ok || template != "red" {
		t.Errorf("unexpected template color: %v", template)
	}

	elements, ok := payload["elements"].([]interface{})
	if !ok || len(elements) != 2 {
		t.Fatalf("expected 2 elements, got %d", len(elements))
	}

	actionElem, ok := elements[1].(map[string]interface{})
	if !ok {
		t.Fatal("expected action element")
	}
	actions, ok := actionElem["actions"].([]interface{})
	if !ok || len(actions) != 2 {
		t.Fatalf("expected 2 action buttons, got %d", len(actions))
	}

	approveBtn := actions[0].(map[string]interface{})
	val, ok := approveBtn["value"].(map[string]interface{})
	if !ok || val["decision"] != "approved" {
		t.Error("unexpected approve button value")
	}

	if !strings.Contains(result, "sess-abc") {
		t.Error("expected session ID in card content")
	}
	if !strings.Contains(result, "rm -rf /") {
		t.Error("expected content in card")
	}
}
