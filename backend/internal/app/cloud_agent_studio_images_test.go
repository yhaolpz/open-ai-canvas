package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"gorm.io/gorm"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

func studioImageRun(t *testing.T, mode string, call cloudAgentCall, nodes ...map[string]any) (*Service, *gorm.DB, *model.CloudAgentExecution) {
	t.Helper()
	t.Setenv("AHAB_COMFYUI_URL", "http://127.0.0.1:8188")
	s, db := agentMediaBatchFixture(t, nodes...)
	catalog := &StudioCatalog{Endpoint: "http://127.0.0.1:8188", Entries: map[string][]string{"workflows": {studioFlows()["ahab-image-1"].File}, "LLM": {studioFlows()["ahab-qwen38"].File, "Qwen3.8-mmproj-BF16.gguf"}}}
	if err := s.syncStudioCatalog(&model.User{ID: "admin", Role: model.UserRoleAdmin}, catalog); err != nil {
		t.Fatal(err)
	}
	req := agentTestRequest()
	req.ChannelID, req.Model, req.ChannelModelKey = studioChannelID, "ahab-qwen38", "ahab-qwen38"
	req.Budget.MaxCredits, req.Budget.MaxGenerationTasks, req.Budget.MaxVideoSeconds, req.Budget.MaxSteps = 0, 1, 1, 1
	req.PermissionMode, req.Prompt = mode, "继续生成第一幕镜头 2–7 的关键帧"
	root, err := s.CreateCloudAgentRun("user", req, "")
	if err != nil {
		t.Fatal(err)
	}
	run, state := agentMediaBatchState(t, s, root.ID)
	state.ActiveTaskID, state.Calls = "", []cloudAgentCall{call}
	if err := s.repo.MutateCloudAgent("user", run.ID, run.Revision, func(current *model.CloudAgentExecution, _ *repository.Repository) error {
		return cloudAgentSave(current, &state)
	}); err != nil {
		t.Fatal(err)
	}
	run, _ = agentMediaBatchState(t, s, run.ID)
	return s, db, run
}

func TestCloudAgentStudioImageAutoPiReplay(t *testing.T) {
	call := agentMediaCall(cloudAgentMediaArgs{Mode: "image", Prompt: "街角雨夜", ChannelID: studioChannelID, ChannelModelKey: "ahab-image-1", Size: "16:9", ImageResolution: "1k"})
	s, db, run := studioImageRun(t, "auto", call)
	// Simulate the runtime retrying the original call after a lost response.
	for range 2 {
		response, err := s.executeCloudAgentRuntimeTool(context.Background(), "user", run.ID, call)
		if err != nil || response.(map[string]any)["content"] != cloudAgentPiAutoMediaPauseText {
			t.Fatalf("Pi image response=%v err=%v", response, err)
		}
		s.approvalFollowUpWg.Wait()
	}
	run, state := agentMediaBatchState(t, s, run.ID)
	if run.Status != "running" || state.MediaTaskID == "" || state.Approval == nil || !state.Approval.Automatic || state.Approval.Decision != "approve" {
		t.Fatalf("auto image not admitted: status=%s failure=%s events=%+v", run.Status, run.FailureMessage, state.Events)
	}
	for _, event := range state.Events {
		if event.Type == "approval_requested" {
			t.Fatal("automatic image displayed an approval card")
		}
	}
	var tasks []model.Task
	if err := db.Where("type = ?", "canvas_image").Find(&tasks).Error; err != nil || len(tasks) != 1 || tasks[0].ApprovalID != state.Approval.ID || tasks[0].AuthorizedChargeMicrocredits != 0 || tasks[0].BillingOrderID != "" {
		t.Fatalf("expected one zero-credit task tied to the decision, count=%d err=%v", len(tasks), err)
	}
}

func TestCloudAgentStudioImageAutoBatch(t *testing.T) {
	image, _ := cloudAgentNodeCapabilityForType("image")
	var nodes, items []map[string]any
	for i := 2; i <= 7; i++ {
		id := fmt.Sprintf("keyframe-%d", i)
		nodes = append(nodes, map[string]any{"id": id, "type": "image", "title": id, "metadata": image.Metadata("雨夜街角")})
		items = append(items, map[string]any{"nodeId": id})
	}
	args, _ := json.Marshal(map[string]any{"mode": "image", "channelId": studioChannelID, "channelModelKey": "ahab-image-1", "size": "16:9", "imageResolution": "1k", "items": items})
	call := cloudAgentCall{ID: "image-batch"}
	call.Function.Name, call.Function.Arguments = "generate_media_batch", string(args)
	s, db, run := studioImageRun(t, "auto", call, nodes...)
	if _, err := s.executeCloudAgentRuntimeTool(context.Background(), "user", run.ID, call); err != nil {
		t.Fatal(err)
	}
	s.approvalFollowUpWg.Wait()
	run, state := agentMediaBatchState(t, s, run.ID)
	if run.Status != "running" || !state.MediaBatch.active() || state.Approval == nil || !state.Approval.Automatic || len(state.MediaBatch.Items) != 6 {
		t.Fatalf("batch did not start automatically: status=%s events=%+v", run.Status, state.Events)
	}
	if strings.Contains(state.Approval.Preview.Description, "积分") || strings.Contains(state.Approval.Preview.Description, "收费") {
		t.Fatal("batch advertised charges for a local run")
	}
	for range 16 {
		done, err := s.stepCloudAgentMediaBatch(context.Background(), "user", run.ID)
		if err != nil {
			t.Fatal(err)
		}
		if done {
			break
		}
		if err := db.Model(&model.Task{}).Where("type = ?", "canvas_image").Updates(map[string]any{"status": model.TaskStatusSucceeded, "result_json": `{"mode":"image","images":[{"storageKey":"resource:ref-one"}]}`}).Error; err != nil {
			t.Fatal(err)
		}
	}
	_, state = agentMediaBatchState(t, s, run.ID)
	if state.Generations != 6 || state.MediaBatch.Phase != cloudAgentMediaBatchPhaseDone {
		t.Fatalf("generation count=%d phase=%s", state.Generations, state.MediaBatch.Phase)
	}
	for _, item := range state.MediaBatch.Items {
		if item.Status != cloudAgentMediaBatchItemSucceeded || len(item.TaskIDs) != 1 {
			t.Fatalf("image did not complete exactly once: %+v", item)
		}
	}
}

func TestCloudAgentStudioImageApprovalBoundaries(t *testing.T) {
	args := cloudAgentMediaArgs{Mode: "image", Prompt: "雨夜", ChannelID: studioChannelID, ChannelModelKey: "ahab-image-1"}
	for _, mode := range []string{"request_approval", "read_only", "auto"} {
		t.Run(mode, func(t *testing.T) {
			s, _, run := studioImageRun(t, mode, agentMediaCall(args))
			if err := s.advanceCloudAgentByID("user", run.ID); err != nil {
				t.Fatal(err)
			}
			run, state := agentMediaBatchState(t, s, run.ID)
			if mode == "request_approval" && (run.Status != "waiting_approval" || state.Approval == nil || state.Approval.Decision != "") {
				t.Fatalf("missing manual approval: status=%s events=%+v", run.Status, state.Events)
			}
			if state.MediaTaskID != "" || (mode == "read_only" && state.Approval != nil) {
				t.Fatalf("unauthorized approval: status=%s", run.Status)
			}
			if mode == "auto" {
				// Simulate an approval checkpoint created by an older version.
				state.Approval.Automatic, state.Approval.Decision, state.Approval.Reason = false, "", ""
				delete(state.Decisions, state.Approval.ID)
				delete(state.DecisionPreparedHashes, state.Approval.ID)
				if err := s.repo.MutateCloudAgent("user", run.ID, run.Revision, func(current *model.CloudAgentExecution, _ *repository.Repository) error {
					current.Status = "waiting_approval"
					return cloudAgentSave(current, &state)
				}); err != nil {
					t.Fatal(err)
				}
				run, _ = agentMediaBatchState(t, s, run.ID)
				response, err := s.executeCloudAgentRuntimeTool(context.Background(), "user", run.ID, agentMediaCall(args))
				if err != nil || response.(map[string]any)["content"] != cloudAgentPiApprovalPauseText {
					t.Fatalf("replayed pending approval did not pause: %v %v", response, err)
				}
				reloaded, _ := agentMediaBatchState(t, s, run.ID)
				if reloaded.Status != "waiting_approval" || reloaded.Revision != run.Revision {
					t.Fatal("replayed pending approval unexpectedly advanced")
				}
			}
		})
	}
}

func TestCloudAgentLocalStudioNoBudget(t *testing.T) {
	t.Setenv("AHAB_COMFYUI_URL", "http://127.0.0.1:8188")
	req := agentTestRequest()
	req.Budget.MaxCredits = 0
	if validateCloudAgentRequest(&req) == nil {
		t.Fatal("third-party run unexpectedly lost its credit ceiling")
	}
	req.ChannelID, req.Model, req.ChannelModelKey = studioChannelID, "ahab-qwen38", "ahab-qwen38"
	req.Budget.MaxGenerationTasks, req.Budget.MaxVideoSeconds, req.Budget.MaxSteps = 1, 1, 2
	if err := validateCloudAgentRequest(&req); err != nil {
		t.Fatal(err)
	}
	if req.Budget.MaxGenerationTasks != 0 || req.Budget.MaxVideoSeconds != 0 || cloudAgentStepLimit(req) != 0 {
		t.Fatal("legacy limits imported into studio")
	}
	policy, _, err := compileCloudAgentPolicies(req, "", "", cloudAgentProfileSnapshot{})
	if err != nil || !strings.Contains(policy, `"localWorkflows":true`) || strings.Contains(policy, `"budget":`) {
		t.Fatalf("studio prompt should not include run budget: %v", err)
	}
	t.Setenv("AHAB_COMFYUI_URL", "https://external.invalid")
	if validateCloudAgentRequest(&req) == nil {
		t.Fatal("nonlocal URL enabled local behavior")
	}
}

func TestCloudAgentStudioLegacyDraftRequiresUserDecision(t *testing.T) {
	for _, choice := range []string{"approve", "reject"} {
		t.Run(choice, func(t *testing.T) {
			call := agentMediaCall(cloudAgentMediaArgs{Mode: "image", Prompt: "雨夜", ChannelID: studioChannelID, ChannelModelKey: "ahab-image-1"})
			s, db, run := studioImageRun(t, "request_approval", call)
			if err := s.advanceCloudAgentByID("user", run.ID); err != nil {
				t.Fatal(err)
			}
			run, state := agentMediaBatchState(t, s, run.ID)
			if state.Approval == nil {
				t.Fatal("missing pending card")
			}
			state.Request.PermissionMode = "auto"
			state.Policy.SystemPolicyVersion, state.Policy.MediaPolicyVersion = 25, 25
			state.Policy.SystemPolicyHash = "0e34bb3d9839b23ffa4bd11c618d47b818815149840aa55a6556e520f5555ee7"
			state.Policy.MediaPolicyHash = "0a9405edcc1c278cabadc116017ef1aea166cb123c21caf1817804813535a1b2"
			if err := s.repo.MutateCloudAgent("user", run.ID, run.Revision, func(current *model.CloudAgentExecution, _ *repository.Repository) error {
				return cloudAgentSave(current, &state)
			}); err != nil {
				t.Fatal(err)
			}
			run, err := s.repo.CloudAgent("user", run.ID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.cloudAgentDecodeForExecution(run); err == nil {
				t.Fatal("legacy approval allowed outside explicit decision")
			}
			if _, err := s.cloudAgentForDecision(run, "unrelated"); err == nil {
				t.Fatal("unrelated approval ID accepted")
			}
			if err := s.DecideCloudAgentApproval("user", run.ID, state.Approval.ID, choice, ""); err != nil {
				t.Fatal(err)
			}
			s.approvalFollowUpWg.Wait()
			run, state = agentMediaBatchState(t, s, run.ID)
			if choice == "reject" && strings.Contains(stringValue(state.Events[len(state.Events)-1].Payload["text"]), "扣费") {
				t.Fatal("local rejection mentioned billing")
			}
			if state.Request.PermissionMode != "request_approval" || state.Policy.SystemPolicyVersion != 26 {
				t.Fatalf("unexpected upgraded policy: %+v", state.Policy)
			}
			var count int64
			if err := db.Model(&model.Task{}).Where("type = ?", "canvas_image").Count(&count).Error; err != nil {
				t.Fatal(err)
			}
			if (choice == "approve" && count != 1) || (choice == "reject" && (count != 0 || run.Status != "rejected")) {
				t.Fatalf("status=%s tasks=%d failure=%s", run.Status, count, run.FailureMessage)
			}
		})
	}
}
