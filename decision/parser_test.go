package decision

import (
	"strings"
	"testing"
)

func TestParseDecisionAfterPriceRange(t *testing.T) {
	analysis := "DOGEUSDT 仍在区间 [0.05547, 0.05613]，没有新的触发信号。"
	response := analysis + "\n\n```json\n" +
		`[{"symbol":"BTCUSDT","action":"update_stop_loss","new_stop_loss":53200,"reasoning":"继续保护空仓利润。"}]` +
		"\n```"

	result, err := parseFullDecisionResponse(response, &Context{})
	if err != nil {
		t.Fatal(err)
	}
	if result.CoTTrace != analysis || len(result.Decisions) != 1 {
		t.Fatalf("incorrect analysis or array: %+v", result)
	}
	d := result.Decisions[0]
	if d.Symbol != "BTCUSDT" || d.Action != ActionUpdateStopLoss || d.NewStopLoss != 53200 || d.DecisionSource != "llm" {
		t.Fatalf("incorrect decision: %+v", d)
	}
}

func TestExtractDecisionsSupportsBareArrayAndQuotedBrackets(t *testing.T) {
	const prose = "观察支撑区间：\n[1588.5, 1592]\n\n"
	response := prose + `[{"action":"wait","reasoning":"词语“回踩”，参照 [A]，以及单个括号 ]。"}]`
	got, analysis, err := extractDecisions(response)
	if err != nil || len(got) != 1 || got[0].Reasoning != "词语“回踩”，参照 [A]，以及单个括号 ]。" {
		t.Fatalf("incorrect decision or punctuation: %+v / %v", got, err)
	}
	if analysis != strings.TrimSpace(prose) {
		t.Fatalf("incorrect analysis: %q", analysis)
	}
}

func TestParserRejectsAmbiguousOrIncompletePayloads(t *testing.T) {
	const bare = `[{"action":"wait"}]`
	block := "```json\n" + bare + "\n```"
	for name, response := range map[string]string{
		"numeric range only":     "价格区间 [0.05547, 0.05613]",
		"malformed fenced":       "```json\n[{\"action\":}]\n```\n" + bare,
		"unclosed fence":         "```json\n" + bare,
		"truncated bare array":   `[{"action":"wait"}`,
		"multiple fenced arrays": block + "\n" + block,
		"mixed arrays":           bare + "\n" + block,
		"multiple bare arrays":   bare + "\n" + bare,
		"unrelated fenced array": "```text\n" + bare + "\n```",
	} {
		t.Run(name, func(t *testing.T) {
			got, _, err := extractDecisions(response)
			if err == nil || len(got) != 0 {
				t.Fatalf("expected no decisions: %+v / %v", got, err)
			}
		})
	}
}
