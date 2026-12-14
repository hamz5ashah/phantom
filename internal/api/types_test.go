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

func TestProgressUsesEngineCounts(t *testing.T) {
	text := "many tokens in one chunk"
	response := &OAResponse{Choices: []oaChoice{{Delta: &oaDelta{Content: &text}}}, Timings: &oaTimings{CacheN: 8, PromptN: 20, PredictedN: 4, PredictedMS: 30}}
	for _, on := range []bool{true, false} {
		req, err := ToOpenAI(&ChatRequest{Monitor: on})
		if err != nil || req.TimingsPerToken != on {
			t.Fatal("timing option", err)
		}
		asm := Assembler{Monitor: on}
		row := asm.Chunk(response)
		if on && (row.PromptEvalCount != 28 || row.EvalCount != 4 || row.EvalDuration != 30000000) {
			t.Fatalf("wrong counts: %+v", row)
		}
		if !on && row.EvalCount != 0 {
			t.Fatal("timings leaked into normal stream")
		}
		asm.Chunk(&OAResponse{Usage: &oaUsage{PromptTokens: 29, CompletionTokens: 5}})
		if final := asm.Final(); final.EvalCount != 5 || final.PromptEvalCount != 29 {
			t.Fatal("did not use final usage")
		}
	}
}
