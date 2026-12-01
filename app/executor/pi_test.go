package executor_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/umputun/revmux/app/executor"
)

func TestPi_textDeltaFlushesActivity(t *testing.T) {
	stream := strings.Join([]string{
		`{"type":"message_update","assistantMessageEvent":{"type":"text_delta","delta":"Checking "}}`,
		`{"type":"message_update","assistantMessageEvent":{"type":"text_delta","delta":"findings\n"}}`,
		`{"type":"message_update","assistantMessageEvent":{"type":"text_delta","delta":"final line without newline"}}`,
		`{"type":"turn_end"}`,
		`{"type":"message_end","message":{"role":"assistant","model":"openai-codex/gpt-6.1-terra","content":[{"type":"text","text":"{\"findings\":[]}"}],"usage":{"input":100,"output":25}}}`,
	}, "\n") + "\n"

	path := writeFixture(t, []byte(stream))
	sink, events := collectSink()
	p := executor.NewPi(fakeRunner("emit", path), executor.Opts{})

	res, err := p.Run(context.Background(), executor.Request{
		Prompt: "merge findings", Model: "openai-codex/gpt-6.1-terra", Effort: "medium",
		Schema: json.RawMessage(`{"type":"object"}`),
	}, sink)
	require.NoError(t, err)
	assert.Equal(t, "openai-codex/gpt-6.1-terra", res.ActualModel)
	assert.Equal(t, 125, res.Tokens)
	assert.JSONEq(t, `{"findings":[]}`, string(res.StructuredOutput))

	activity := eventsOf(events(), executor.EventActivity)
	assert.Equal(t, []string{"Checking findings", "final line without newline"}, activity)
}

func TestPi_multiTurnPrefersFinalAnswerJSON(t *testing.T) {
	stream := strings.Join([]string{
		`{"type":"tool_execution_start","toolName":"read","args":{"path":"app/main.go"}}`,
		`{"type":"message_end","message":{"role":"assistant","model":["kimi-coding","k3.1-pro"],"content":[{"type":"text","text":"Config sample: {\"unrelated\":true}"}],"usage":{"input":40,"output":10}}}`,
		`{"type":"message_end","message":{"role":"assistant","model":["kimi-coding","k3.1-pro"],"content":[{"type":"text","text":"{\"findings\":[{\"id\":\"1\"}]}"}],"usage":{"input":60,"output":20}}}`,
	}, "\n") + "\n"

	path := writeFixture(t, []byte(stream))
	sink, events := collectSink()
	p := executor.NewPi(fakeRunner("emit", path), executor.Opts{})

	res, err := p.Run(context.Background(), executor.Request{Prompt: "review"}, sink)
	require.NoError(t, err)
	assert.Equal(t, "kimi-coding/k3.1-pro", res.ActualModel)
	assert.Equal(t, 130, res.Tokens)
	assert.JSONEq(t, `{"findings":[{"id":"1"}]}`, string(res.StructuredOutput))
	assert.Equal(t, []string{"read app/main.go"}, eventsOf(events(), executor.EventProgress))
}

func TestPi_fallsBackToEarlierTurnWhenFinalTurnHasNoJSON(t *testing.T) {
	stream := strings.Join([]string{
		`{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"{\"findings\":[]}"}]}}`,
		`{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"Done."}]}}`,
	}, "\n") + "\n"

	path := writeFixture(t, []byte(stream))
	p := executor.NewPi(fakeRunner("emit", path), executor.Opts{})

	res, err := p.Run(context.Background(), executor.Request{Prompt: "review"}, discardSink())
	require.NoError(t, err)
	assert.JSONEq(t, `{"findings":[]}`, string(res.StructuredOutput))
}
