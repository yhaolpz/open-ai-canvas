package app

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"yingce/backend/internal/model"
	"yingce/backend/internal/prompts"
)

func TestStudioPromptRouting(t *testing.T) {
	s, db := newChannelModelTestService(t)
	if err := db.AutoMigrate(&model.PromptTemplate{}, &model.UserPromptCustomization{}); err != nil {
		t.Fatal(err)
	}
	user := &model.User{ID: "studio-prompts-user", Role: model.UserRoleAdmin}
	if err := s.EnsureDefaultPromptTemplates(); err != nil {
		t.Fatal(err)
	}
	test := func(in canvasGenerationInput, userID string) string {
		t.Helper()
		if err := s.applyStudioSystemPrompt(context.Background(), userID, &in); err != nil {
			t.Fatal(err)
		}
		key := in.Config.Model
		g, e := studioBuild(studioFlows()[key], key, in, nil)
		if e != nil {
			t.Fatal(e)
		}
		for _, n := range g {
			switch n.Class {
			case "ZealmanLLM_Generate":
				return fmt.Sprint(n.Inputs["系统提示词"])
			case "ShortDramaH3Optimize":
				return fmt.Sprint(n.Inputs["system_prompt"])
			}
		}
		return ""
	}
	b := canvasGenerationInput{Mode: "text", Config: providerConfig{Model: "ahab-qwen38"}, Metadata: sv{"promptTemplateOperation": promptOperationStoryboardPlan}, Prompt: "分成两镜"}
	v := canvasGenerationInput{Mode: "video", Config: providerConfig{Model: "ahab-video-1"}, Prompt: "一片叶子"}
	for op, in := range map[string]canvasGenerationInput{prompts.OperationStudioBoardSystem: b, prompts.OperationStudioH3System: v} {
		orig := test(in, user.ID)
		if len(orig) < 150 || (in.Mode == "video" && !strings.Contains(orig, "{{duration}}")) {
			t.Fatal(op, orig)
		}
		for _, mode := range []string{"append", "rewrite"} {
			_, err := s.UpdateUserPromptCustomization(user, op, UserPromptCustomizationRequest{Mode: mode, Content: "QA-" + op})
			if err != nil {
				t.Fatal(err)
			}
			got := test(in, user.ID)
			if !strings.Contains(got, "QA-"+op) || strings.Contains(got, orig[:50]) != (mode == "append") || test(in, "isolation") != orig {
				t.Fatal(op, mode, got)
			}
		}
		if e := s.ResetUserPromptCustomization(user, op); e != nil || test(in, user.ID) != orig {
			t.Fatal(e)
		}
	}
	v.Config.StudioVideo = &studioVideoOptions{Flow: 1, PromptMode: "h3"}
	if test(v, user.ID) != "" {
		t.Fatal("double conversion")
	}
	b.Metadata = sv{"studioOperation": "storyboard"}
	if got := test(b, user.ID); !strings.Contains(got, "You write shots") {
		t.Fatal("canvas board missing system")
	}
	b.Metadata = nil
	ctx := context.WithValue(context.Background(), mediaExecutionTaskKey{}, model.Task{Operation: "storyboard"})
	if !studioStoryboardTask(ctx, b) || studioJobCode(ctx, b, nil) != 2 {
		t.Fatal("storyboard task is not routed")
	}
	b.Metadata = nil
	if strings.Contains(test(b, user.ID), "JSON") {
		t.Fatal("overrode normal chat")
	}
}
func TestStudioFlowOptions(t *testing.T) {
	for _, num := range []int{1, 2, 3, 4} {
		key := fmt.Sprintf("ahab-video-%d", num)
		real := false
		o := studioVideoOptions{Flow: num, Steps: 14, Style: "action", Face: "quality", MP: .5, Realism: &real, Engine: "pika", Motion: true, Cinematic: true, Mystic: true, Upscale: "seed", Tiling: true, Scale: .5, Transition: 5}
		in := canvasGenerationInput{Mode: "video", Config: providerConfig{Model: key, VideoSeconds: "5", StudioVideo: &o}, Prompt: "镜头右移"}
		g, err := studioBuild(studioFlows()[key], key, in, nil)
		if err != nil {
			t.Fatal(err)
		}
		if g["optimize"].Inputs["natural_prompt"] != in.Prompt || g["h3prompt"].Inputs["optimized_prompt"] == nil {
			t.Fatal(key, "natural prompt disconnected")
		}
		if num == 1 || num == 3 {
			if g["36"].Inputs["face_refine_mode"] != "quality" || g["motion"].Inputs == nil || g["12"].Inputs == nil || g["8"].Inputs == nil || g["6"].Inputs == nil {
				t.Fatal(key, "options not applied")
			}
		}
		switch num {
		case 1:
			if g["26"].Inputs["transition_step"] != 5 || g["26"].Inputs["highres_tiling"] != true {
				t.Fatal(key)
			}
		case 2:
			o.Engine = "pi"
			o.PiSteps = 4
			g, err = studioBuild(studioFlows()[key], key, in, []string{"a.png"})
			if err != nil || g["50"].Inputs["steps"] != 4 || g["optimize"].Inputs["mode"] != "first" {
				t.Fatal(key, err)
			}
		case 3:
			if g["upFinish"].Inputs == nil {
				t.Fatal(key)
			}
		case 4:
			if g["50"].Inputs["steps"] != 14 || g["36"].Inputs != nil {
				t.Fatal(key)
			}
		}
	}
}
