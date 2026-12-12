package app

import (
	"context"
	"regexp"
	"testing"
	"yingce/backend/internal/model"
)

func TestStudioJobs(t *testing.T) {
	ctx := context.Background()
	g := studioGraph{"1": {Class: "SaveVideo", Inputs: map[string]any{"filename_prefix": "Ahab/video"}}}
	a := canvasGenerationInput{Mode: "text", AgentRequests: &agentToolRequests{}}
	if studioJobCode(ctx, a, g) != 0 {
		t.Fatal("agent visible")
	}
	a.AgentRequests = nil
	if studioJobCode(context.WithValue(ctx, mediaExecutionTaskKey{}, model.Task{Operation: cloudAgentStepOperation}), a, g) != 0 {
		t.Fatal("step visible")
	}
	if studioJobCode(ctx, a, g) != 1 {
		t.Fatal("ordinary prompt hidden")
	}
	a.Metadata = map[string]any{"dramaJobKind": "script"}
	if studioJobCode(ctx, a, g) != 2 {
		t.Fatal("storyboard")
	}
	a.Metadata["dramaJobKind"] = "segment_prompt"
	if studioJobCode(ctx, a, g) != 3 {
		t.Fatal("H3")
	}
	a.Mode = "video"
	a.Config.Model = "ahab-video-1"
	a.AgentRequests = &agentToolRequests{}
	p := studioSubmission(ctx, g, a)
	if matched, _ := regexp.MatchString("^a4ab910a-[a-f0-9]{4}-8[a-f0-9]{3}-[89ab][0-9a-f]{3}-[a-f0-9]{12}$", p["prompt_id"].(string)); !matched || p["prompt_id"] == studioSubmission(ctx, g, a)["prompt_id"] || g["1"].Inputs["filename_prefix"] != "Ahab/创作台--视频生成二采" {
		t.Fatalf("%+v", p)
	}
}
