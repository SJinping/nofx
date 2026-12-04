package decision

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// parseFullDecisionResponse 解析AI的完整决策响应
func parseFullDecisionResponse(aiResponse string, ctx *Context) (*FullDecision, error) {
	decisions, cotTrace, err := extractDecisions(aiResponse)
	if err != nil {
		return &FullDecision{
			CoTTrace:  cotTrace,
			Decisions: []Decision{},
		}, fmt.Errorf("提取决策失败: %w\n\n=== AI思维链分析 ===\n%s", err, cotTrace)
	}

	// 3. 可选：在验证前裁剪 AI 给出的过高杠杆，确保 validation 和最终执行使用同一杠杆
	applyLeverageClip(decisions, ctx)

	// 4. Validate each semantic action independently; invalid actions remain in
	// the batch with ValidationError set so valid actions can still execute.
	validateDecisions(decisions, ctx)

	return &FullDecision{
		CoTTrace:  cotTrace,
		Decisions: decisions,
	}, nil
}

var (
	markdownFence     = regexp.MustCompile("(?m)^[ \t]*```([^`\r\n]*)\r?$")
	bareDecisionStart = regexp.MustCompile(`(?m)^[ \t]*(\[[ \t\r\n]*(?:\{|\]))`)
)

type decisionPayload struct {
	start int
	json  string
}

// findDecisionPayload recognizes a Markdown JSON block or a standalone array
// at the end of the response. Numeric intervals in the analysis are prose.
func findDecisionPayload(response string) (decisionPayload, error) {
	var payloads []decisionPayload
	addBare := func(start, end int) {
		text := response[start:end]
		if match := bareDecisionStart.FindStringSubmatchIndex(text); match != nil {
			payloads = append(payloads, decisionPayload{start + match[2], strings.TrimSpace(text[match[2]:])})
		}
	}

	fences := markdownFence.FindAllStringSubmatchIndex(response, -1)
	textStart := 0
	for i := 0; i < len(fences); i++ {
		open := fences[i]
		addBare(textStart, open[0])
		lang := strings.TrimSpace(response[open[2]:open[3]])
		bodyStart := open[1]
		i++
		for i < len(fences) && strings.TrimSpace(response[fences[i][2]:fences[i][3]]) != "" {
			i++
		}
		bodyEnd := len(response)
		if i < len(fences) {
			bodyEnd = fences[i][0]
			textStart = fences[i][1]
		} else {
			textStart = bodyEnd
		}
		body := strings.TrimSpace(response[bodyStart:bodyEnd])
		isDecisionBlock := strings.EqualFold(lang, "json") || (lang == "" && strings.HasPrefix(body, "["))
		if isDecisionBlock {
			if i == len(fences) {
				return decisionPayload{}, fmt.Errorf("JSON决策代码块未闭合")
			}
			payloads = append(payloads, decisionPayload{open[0], body})
		}
	}
	addBare(textStart, len(response))

	switch len(payloads) {
	case 0:
		return decisionPayload{}, fmt.Errorf("无法找到JSON数组起始")
	case 1:
		return payloads[0], nil
	default:
		return decisionPayload{}, fmt.Errorf("发现多个JSON决策块，无法确定要执行的决策")
	}
}

func extractDecisions(response string) ([]Decision, string, error) {
	payload, err := findDecisionPayload(response)
	if err != nil {
		return nil, strings.TrimSpace(response), err
	}
	analysis := strings.TrimSpace(response[:payload.start])
	if !strings.HasPrefix(payload.json, "[") {
		return nil, analysis, fmt.Errorf("JSON解析失败: 决策必须是数组")
	}

	var decisions []Decision
	if err := json.Unmarshal([]byte(payload.json), &decisions); err != nil {
		// Retain compatibility with malformed typographic quotes, without
		// changing valid Chinese punctuation inside a JSON string.
		fixed := fixMissingQuotes(payload.json)
		if fixed == payload.json || json.Unmarshal([]byte(fixed), &decisions) != nil {
			return nil, analysis, fmt.Errorf("JSON解析失败: %w", err)
		}
	}

	for i := range decisions {
		decisions[i].DecisionSource = "llm"
		decisions[i].TargetMetrics = nil
		decisions[i].RealtimeTargetMetrics = nil
	}
	return decisions, analysis, nil
}

func fixMissingQuotes(jsonStr string) string {
	return strings.NewReplacer("“", `"`, "”", `"`, "‘", "'", "’", "'").Replace(jsonStr)
}
