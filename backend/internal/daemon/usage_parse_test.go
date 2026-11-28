package daemon

import (
	"testing"

	"github.com/ayyshim/teef/backend/internal/domain"
)

// The Claude result event's usage and cost are kept on the parser state for the job report.
func TestClaudeResultUsageIsCaptured(t *testing.T) {
	st := &StreamParserState{}
	ParseCLILine("claude", `{"type":"result","subtype":"success","is_error":false,"result":"All done","num_turns":7,"duration_ms":4200,"total_cost_usd":0.1234,"usage":{"input_tokens":12,"output_tokens":3400,"cache_read_input_tokens":250000,"cache_creation_input_tokens":31000}}`, st, nil)
	want := domain.PodUsage{Runs: 1, Turns: 7, CostUSD: 0.1234, InputTokens: 12, OutputTokens: 3400, CacheReadTokens: 250000, CacheWriteTokens: 31000}
	if st.Usage == nil || *st.Usage != want {
		t.Fatalf("usage = %+v, want %+v", st.Usage, want)
	}

	plain := &StreamParserState{}
	ParseCLILine("claude", `{"type":"result","subtype":"success","result":"ok"}`, plain, nil)
	if plain.Usage != nil {
		t.Fatalf("no usage reported, got %+v", plain.Usage)
	}
}
