package app

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	agenttool "yingce/backend/internal/agent/tool"
)

var (
	cloudAgentChoiceQuestion = regexp.MustCompile(`(?:请[您你]?选|你想|您想|你希望|您希望|你倾向|您倾向|哪[个一条种项版]|想先|选一|挑一|要不要|下一步怎么|接下来怎么|怎么推进|回复(?:数字|编号))`)
	cloudAgentChoiceItem     = regexp.MustCompile(`^(?:[（(]?([1-9A-Ia-i])[.．、:：）)]|([①②③④⑤⑥⑦⑧⑨])|[-*•])\s*(.+)$`)
)

// 旧版提示词和部分模型会把问题写成正文。只识别明确请用户选择的列表，
// 在催办或派发工具前改用 ask_user，避免先前排队的“继续”被当成本次答案。
func cloudAgentChoiceStep(text string, calls []cloudAgentCall) (string, []cloudAgentCall) {
	var ask *cloudAgentCall
	for i := range calls {
		if calls[i].Function.Name == agenttool.AskUser {
			ask = &calls[i]
			// 同一步的工具可能并发执行。只交付提问，不让写入抢在用户选择之前。
			calls = calls[i : i+1]
			break
		}
	}
	if !strings.Contains(text, "\n") || !cloudAgentChoiceQuestion.MatchString(text) {
		return text, calls
	}
	lines := strings.Split(text, "\n")
	clean := func(s string) string {
		return strings.TrimSpace(strings.ReplaceAll(strings.TrimSpace(s), "**", ""))
	}
	inCode := false
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inCode = !inCode
		}
		if inCode {
			continue
		}
		question := strings.TrimLeft(clean(line), "# ")
		if !cloudAgentChoiceQuestion.MatchString(question) || !strings.ContainsAny(question, "?？:：") || strings.HasPrefix(question, "为什么") {
			continue
		}
		keepList := utf8.RuneCountInString(question) > 400
		var options []map[string]string
		for _, raw := range lines[i+1:] {
			entry := clean(raw)
			if entry == "" {
				continue
			}
			match := cloudAgentChoiceItem.FindStringSubmatch(entry)
			if match == nil {
				break
			}
			index := len(options)
			if index >= 6 {
				keepList = true
				break
			}
			marker := strings.ToUpper(match[1] + match[2])
			label := strings.TrimSpace(match[3])
			if label == "" ||
				(marker != "" && marker != string('1'+rune(index)) && marker != string('A'+rune(index)) && marker != string('①'+rune(index))) {
				options = nil
				break
			}
			if utf8.RuneCountInString(label) > 120 {
				keepList = true
			}
			options = append(options, map[string]string{"label": label})
		}
		if len(options) < 2 {
			continue
		}
		body := strings.TrimSpace(strings.Join(lines[:i], "\n"))
		// 超过表单容量时保留全文和原编号，仍允许用户输入其余选项，不截掉原意。
		if keepList {
			body = text
			question = "请从上文选择一个方向，也可以直接输入其他选项。"
			for j, option := range options {
				option["label"] = strconv.Itoa(j+1) + ". " + truncateRunes(option["label"], 100)
			}
		}
		if ask == nil {
			args, _ := json.Marshal(map[string]any{"question": question, "options": options})
			ask = &cloudAgentCall{ID: "ask-" + newID()}
			ask.Function.Name, ask.Function.Arguments = agenttool.AskUser, string(args)
		}
		if body == "" {
			// 用完整消息收束同 ID 的流式草稿，防止卡片与编号列表重复。
			body = "等你选好后再继续。"
		}
		return body, []cloudAgentCall{*ask}
	}
	return text, calls
}
