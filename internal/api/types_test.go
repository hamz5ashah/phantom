package api

import "testing"

func TestToolResultsPairWithTheirCalls(t *testing.T) {
	var a, b ToolCall
	a.Function.Name, b.Function.Name = "read_file", "list_dir"
	oa, err := ToOpenAI(&ChatRequest{Messages: []Message{
		{Role: "user", Content: "go"},
		{Role: "assistant", ToolCalls: []ToolCall{a, b}},
		{Role: "tool", ToolName: "read_file", Content: "A"},
		{Role: "tool", ToolName: "list_dir", Content: "B"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	calls := oa.Messages[1].ToolCalls
	if len(calls) != 2 || calls[0].ID == calls[1].ID {
		t.Fatalf("calls = %+v", calls)
	}
	if oa.Messages[2].ToolCallID != calls[0].ID || oa.Messages[3].ToolCallID != calls[1].ID {
		t.Errorf("tool results paired with %q and %q, want %q and %q",
			oa.Messages[2].ToolCallID, oa.Messages[3].ToolCallID, calls[0].ID, calls[1].ID)
	}
}
