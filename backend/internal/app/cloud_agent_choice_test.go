package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"yingce/backend/internal/model"
)

const agentChoiceExample = "已生成 7 张关键帧。\n\n接下来你想怎么推进？\n\n1. 把 7 张关键帧绑定到分镜脚本对应行\n2. 继续生成第二幕（镜头 8–13）的关键帧\n3. 调整某个镜头的提示词后重新生成\n4. 搭分镜看板，按幕归组方便整体管理"

func TestCloudAgentChoiceReturnsEarlyInterjection(t *testing.T) {
	s, db, _ := agentMediaFixture(t)
	req := agentTestRequest()
	req.PermissionMode = "auto"
	root, err := s.CreateCloudAgentRun("user", req, "")
	if err != nil {
		t.Fatal(err)
	}
	run, state := agentInterjectionState(t, s, root.ID)
	state.Plan = []cloudAgentPlanItem{{ID: "1", Title: "第二幕", Status: "doing"}}
	if err := cloudAgentSave(run, &state); err != nil {
		t.Fatal(err)
	}
	if err := db.Save(run).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.InterjectCloudAgent("user", root.ID, "early", "继续"); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"text": agentChoiceExample})
	if err := db.Model(&model.Task{}).Where("id = ?", root.ID).Updates(map[string]any{"status": model.TaskStatusSucceeded, "result_json": string(raw)}).Error; err != nil {
		t.Fatal(err)
	}
	for range 4 {
		if err := s.advanceCloudAgentByID("user", root.ID); err != nil {
			t.Fatal(err)
		}
	}
	run, state = agentInterjectionState(t, s, root.ID)
	if run.Status != "completed" || state.ActiveTaskID != "" || state.ActionNudged || state.RequiredActionNudged || len(state.PendingInterjections) != 0 || agentHasEvent(state, "user_interjection_delivered") {
		t.Fatalf("unexpected continuation: status=%s, task=%s, steps=%d", run.Status, state.ActiveTaskID, state.Step)
	}
	dropped, questions := false, 0
	for _, event := range state.Events {
		switch event.Type {
		case "user_interjection_dropped":
			dropped = event.Payload["messageId"] == "early" && event.Payload["text"] == "继续"
		case "user_question":
			opts, _ := event.Payload["options"].([]any)
			if len(opts) != 4 || event.Payload["question"] != "接下来你想怎么推进？" {
				t.Fatalf("unexpected question: %v", event.Payload)
			}
			questions++
		case "assistant_message":
			if event.Payload["text"] != "已生成 7 张关键帧。" {
				t.Fatal("duplicated plain options")
			}
		}
	}
	if !dropped || questions != 1 || state.PendingConfirmationFingerprint == "" {
		t.Fatalf("returned=%v, questions=%d", dropped, questions)
	}
	req.IdempotencyKey = "user-picked-after-pause"
	req.Prompt = "第二个"
	child, err := s.CreateCloudAgentRun("user", req, root.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, next := agentInterjectionState(t, s, child.ID)
	history, _ := json.Marshal(next.Canonical.Messages)
	if !strings.Contains(string(history), "2. 继续生成第二幕") || strings.Contains(string(history), "【用户插话】继续") {
		t.Fatal("next turn lost the choices or replayed an earlier interjection")
	}
}

func TestCloudAgentChoicePiPausesBeforeOtherTools(t *testing.T) {
	s, db, id := piOutputLimitFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	done := make(chan error, 1)
	var delivered any
	go func() {
		var err error
		delivered, err = s.cloudAgentPiModel(ctx, "user", id, map[string]json.RawMessage{"messages": json.RawMessage(`[{"role":"user","content":"继续"}]`)})
		done <- err
	}()
	var task string
	for task == "" {
		_, state := agentInterjectionState(t, s, id)
		task = state.ActiveTaskID
		select {
		case err := <-done:
			t.Fatalf("model ended before mock result: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(20 * time.Millisecond):
		}
	}
	if _, err := s.InterjectCloudAgent("user", id, "early", "继续"); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"text": agentChoiceExample, "toolCalls": []cloudAgentCall{cloudAgentPairingCall("write", "canvas_create_storyboard", "{}")}})
	if err := db.Model(&model.Task{}).Where("id = ?", task).Updates(map[string]any{"status": model.TaskStatusSucceeded, "result_json": string(raw)}).Error; err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	_, state := agentInterjectionState(t, s, id)
	if len(state.Calls) != 1 || state.Calls[0].Function.Name != "ask_user" {
		t.Fatalf("unsafe calls: %v", state.Calls)
	}
	encoded, _ := json.Marshal(delivered)
	var wire struct {
		Calls []map[string]json.RawMessage `json:"toolCalls"`
	}
	if err := json.Unmarshal(encoded, &wire); err != nil || len(wire.Calls) != 1 {
		t.Fatalf("invalid Pi model reply: %s", encoded)
	}
	result, err := s.cloudAgentPiTool(ctx, "user", id, wire.Calls[0])
	if err != nil {
		t.Fatal(err)
	}
	if result.(map[string]any)["terminate"] != true {
		t.Fatalf("Pi still running: %v", result)
	}
	if err := s.completeCloudAgentPiRun("user", id); err != nil {
		t.Fatal(err)
	}
	run, state := agentInterjectionState(t, s, id)
	if run.Status != "completed" || !agentHasEvent(state, "user_question") || !agentHasEvent(state, "user_interjection_dropped") || agentHasEvent(state, "user_interjection_delivered") || state.PiResumePrompt != "" {
		t.Fatalf("Pi did not stop at user choice: %s", run.Status)
	}
}

func TestCloudAgentChoicePreservesReportsAndNativeQuestions(t *testing.T) {
	write := cloudAgentPairingCall("write", "canvas_create_storyboard", "{}")
	for _, text := range []string{"已完成以下操作：\n1. 创建分镜\n2. 生成图片", "为什么选择这套方案？\n1. 省时\n2. 稳定", "你想怎么推进？\n1. 生成", "你想怎么推进？\n1. 甲\n3. 乙"} {
		if got, calls := cloudAgentChoiceStep(text, []cloudAgentCall{write}); got != text || len(calls) != 1 || calls[0] != write {
			t.Fatalf("false choice: %q", text)
		}
	}
	ask := cloudAgentPairingCall("native", "ask_user", `{"question":"方向","options":[{"label":"甲"},{"label":"乙"}]}`)
	if _, calls := cloudAgentChoiceStep("", []cloudAgentCall{write, ask, write}); len(calls) != 1 || calls[0] != ask {
		t.Fatalf("native question overwritten: %v", calls)
	}
	if _, calls := cloudAgentChoiceStep("**请选择方向：**\nA. **甲**\nB. 乙", nil); len(calls) != 1 || !strings.Contains(calls[0].Function.Arguments, "甲") {
		t.Fatal("missed markdown options")
	}
	state := cloudAgentPairingState(ask, write)
	cloudAgentToolResult("test", state, ask, map[string]any{"phase": "question"}, nil)
	skipRemainingCloudAgentCalls("test", state)
	assertCloudAgentToolCallPairing(t, state.Canonical.Messages)
}

func TestCloudAgentChoiceLongListsStillRequireInput(t *testing.T) {
	for _, text := range []string{
		strings.Repeat("序", 401) + "你想选哪个？\n1. 甲\n2. 乙",
		"你想先做哪个？\n1. " + strings.Repeat("甲", 121) + "\n2. 乙",
		"你想选哪个？\n1. 甲\n2. 乙\n3. 丙\n4. 丁\n5. 戊\n6. 己\n7. 庚",
	} {
		body, calls := cloudAgentChoiceStep(text, []cloudAgentCall{cloudAgentPairingCall("write", "canvas_create_storyboard", "{}")})
		if body != text || len(calls) != 1 || calls[0].Function.Name != "ask_user" {
			t.Fatal("lost long choice or retained a write")
		}
		result, err := cloudAgentAskUser(calls[0])
		if err != nil || result.(map[string]any)["phase"] != "question" || result.(map[string]any)["allowFreeform"] != true {
			t.Fatalf("invalid fallback: %v", err)
		}
	}
}
