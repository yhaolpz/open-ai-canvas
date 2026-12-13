package app

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"yingce/backend/internal/model"
	"yingce/backend/internal/production"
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
	run := dramaRun{project: &model.Project{ID: "studio-drama"}}
	script := b
	script.Metadata = run.metadata(&model.DramaJob{Kind: model.DramaJobScript, ID: "script-job"})
	script.Prompt = "用户原文只应进入任务消息"
	adapted := production.ScriptSystemPrompt(production.SourceNovel, production.NovelDialogueAdapted)
	script.Config.SystemPrompt = adapted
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
			if op == prompts.OperationStudioBoardSystem {
				if system := test(script, user.ID); !strings.HasPrefix(system, got) || !strings.HasSuffix(system, adapted) {
					t.Fatalf("lost storyboard customization or drama dialogue rules (%s): %s", mode, system)
				}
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
	board := test(b, user.ID)
	if !strings.Contains(board, "你是短剧分镜导演") {
		t.Fatal("canvas board missing system")
	}
	for _, rules := range []string{
		adapted,
		production.ScriptSystemPrompt(production.SourceNovel, production.NovelDialogueVerbatim),
		production.ScriptSystemPrompt(production.SourceScript, ""),
		production.ScriptSystemPrompt(production.SourceStoryboard, ""),
	} {
		script.Config.SystemPrompt = rules
		got := test(script, user.ID)
		if !strings.HasPrefix(got, board) || !strings.Contains(got, "本轮对白模式") || !strings.HasSuffix(got, rules) || strings.Contains(got, script.Prompt) {
			t.Fatalf("wrong script system: %s", got)
		}
	}
	for _, other := range []string{"", dramaSkillReaderSystem, adapted + script.Prompt} {
		script.Config.SystemPrompt = other
		if test(script, user.ID) != board {
			t.Fatal("skill selection or untrusted text changed the storyboard system")
		}
	}
	b.Config.SystemPrompt = adapted
	if test(b, user.ID) != board {
		t.Fatal("ordinary canvas received drama instructions")
	}
	b.Config.SystemPrompt = ""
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
		o := studioVideoOptions{Flow: num, Steps: 14, Style: "action", Face: "quality", Realism: &real, Engine: "pika", Motion: true, Cinematic: true, Mystic: true, Upscale: "seed", Tiling: true, Scale: .5, Transition: 5}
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

func TestStudioDramaTailReference(t *testing.T) {
	for _, flow := range []int{1, 2, 3, 4} {
		key := fmt.Sprintf("ahab-video-%d", flow)
		in := canvasGenerationInput{
			Mode: "video", Metadata: map[string]any{}, studioSystem: "{{mode_instruction}}",
			Config:          providerConfig{Model: key, Size: "9:16", VQuality: "480p", VideoSeconds: "5"},
			ReferenceImages: []providerMedia{{ID: "first-frame", Role: "reference_image"}, {ID: "cast:actor"}},
		}
		request := DramaSegmentRequest{TailFrameAsReference: true, Header: dramaTailReferenceHeader,
			References: []DramaSegmentReference{{CastID: "actor", Label: "参考图1", Sent: true}}}
		in.Prompt = request.submissionPrompt(model.DramaSegment{VideoPrompt: "参考图1的人物起身。"}, in.Metadata)
		g, err := studioBuild(studioFlows()[key], key, in, []string{"tail.png", "character.png"})
		if err != nil {
			t.Fatal(key, err)
		}
		v := g[[]string{"", "20", "172", "72", "72"}[flow]].Inputs
		opt := g["optimize"].Inputs
		if opt["mode"] != "reference" || opt["reference_tags"] != "<Picture 1> <Picture 2>" ||
			opt["natural_prompt"] != "以参考图1作为本段的开场参考。\n\n参考图2的人物起身。" ||
			fmt.Sprint(v["ref_images.ref_image_0"]) != "[reference0 0]" || fmt.Sprint(v["ref_images.ref_image_1"]) != "[reference1 0]" ||
			v["first_frame"] != nil || g["guide0"].Inputs != nil {
			t.Fatal(key, "tail and character must remain ordered references", v, opt)
		}
	}
	in := canvasGenerationInput{ReferenceImages: []providerMedia{{Role: "reference_image"}}}
	if p, err := planStudioPictures(in, 1, 2, studioVideoOptions{}); err != nil || p.first != -1 || len(p.refs) != 1 {
		t.Fatal("explicit reference must not become a pi first frame", p, err)
	}
	in.ReferenceImages[0].Role = "unknown"
	if _, err := planStudioPictures(in, 1, 2, studioVideoOptions{}); err == nil {
		t.Fatal("unknown role accepted")
	}
}

func TestStudioPictureInputs(t *testing.T) {
	for _, flow := range []int{1, 2, 3, 4} {
		key := fmt.Sprintf("ahab-video-%d", flow)
		opts := studioVideoOptions{Flow: flow, Face: "quality", PromptMode: "natural"}
		in := canvasGenerationInput{Mode: "video", Prompt: "图一开场，图二参考服装，图三收尾", studioSystem: "{{mode_instruction}}", Config: providerConfig{Model: key, Size: "9:16", VQuality: "480p", VideoSeconds: "5", StudioVideo: &opts}, ReferenceImages: []providerMedia{{Role: "first_frame"}, {Role: "reference"}, {Role: "last_frame"}}}
		g, err := studioBuild(studioFlows()[key], key, in, []string{"a.png", "b.png", "c.png"})
		if err != nil {
			t.Fatal(key, err)
		}
		source := []string{"", "20", "172", "72", "72"}[flow]
		v := g[source].Inputs
		opt := g["optimize"].Inputs
		if v["width"] != 480 || v["height"] != 864 || v["length"] != 124 || opt["mode"] != "reference" || opt["reference_tags"] != "<Picture 1> <Picture 2> <Picture 3>" || v["ref_images.ref_image_3"] != nil {
			t.Fatal(key, v, opt)
		}
		for i, role := range []string{"首帧", "普通参考图", "尾帧"} {
			port := fmt.Sprintf("ref_images.ref_image_%d", i)
			note := fmt.Sprintf("图 %d 是%s <Picture %d>", i+1, role, i+1)
			if fmt.Sprint(v[port]) != fmt.Sprintf("[reference%d 0]", i) || !strings.Contains(fmt.Sprint(opt["system_prompt"]), note) {
				t.Fatal(key, role, v[port], opt)
			}
		}
		for _, i := range []int{0, 2} {
			guide := g[fmt.Sprintf("guide%d", i)].Inputs
			if guide["frame_idx"] != -i/2 || fmt.Sprint(guide["image"]) != fmt.Sprintf("[reference%d 0]", i) {
				t.Fatal(key, guide)
			}
		}
		if flow == 1 || flow == 3 {
			face := g["36"].Inputs
			if fmt.Sprint(face["first_image"], face["ref_image_1"], face["last_image"]) != "[reference0 0] [reference1 0] [reference2 0]" {
				t.Fatal(key, face)
			}
		}
		in.ReferenceImages = []providerMedia{{Role: "last_frame"}, {Role: "first_frame"}}
		g, err = studioBuild(studioFlows()[key], key, in, []string{"z.png", "a.png"})
		if err != nil {
			t.Fatal(key, err)
		}
		if flow == 2 {
			source = "48"
		}
		v = g[source].Inputs
		first, last := v["first_frame"], v["last_frame"]
		if flow == 2 {
			first, last = g["59"].Inputs["image"], g["60"].Inputs["image"]
		}
		if g["optimize"].Inputs["mode"] != "first_last" || fmt.Sprint(first) != "[reference1 0]" || fmt.Sprint(last) != "[reference0 0]" {
			t.Fatal(key, "start/end order", v)
		}
		in.ReferenceImages[0].Role = "first_frame"
		if _, err = studioBuild(studioFlows()[key], key, in, []string{"a.png", "b.png"}); err == nil {
			t.Fatal(key, "duplicate first frame accepted")
		}
		in.ReferenceImages = []providerMedia{{Role: "last_frame"}}
		g, err = studioBuild(studioFlows()[key], key, in, []string{"z.png"})
		if err != nil || !strings.Contains(fmt.Sprint(g["optimize"].Inputs["system_prompt"]), "L2VA") {
			t.Fatal(key, "missing L2VA", err)
		}
	}
}
