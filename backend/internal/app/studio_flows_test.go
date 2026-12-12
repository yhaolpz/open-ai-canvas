package app

import (
	"slices"
	"testing"
	"yingce/backend/internal/model"
)

func TestStudioModelCatalog(t *testing.T) {
	s, _ := newChannelModelTestService(t)
	actor := &model.User{ID: "admin", Role: model.UserRoleAdmin}
	c := &StudioCatalog{Endpoint: "http://127.0.0.1:8188", Entries: map[string][]string{"LLM": {"Qwen3.8-mmproj-BF16.gguf"}}}
	for _, f := range studioFlows() {
		c.Entries["workflows"] = append(c.Entries["workflows"], f.File)
	}
	for range 2 {
		if err := s.syncStudioCatalog(actor, c); err != nil {
			t.Fatal(err)
		}
	}
	for _, k := range []string{"ahab-video-1", "ahab-video-3", "ahab-video-4"} {
		p, e := s.dramaVideoProfile(DramaModelChoice{ChannelID: studioChannelID, ModelKey: k})
		if e != nil {
			t.Fatal(k, e)
		}
		if p.tailFrameOperation(true) != "reference_to_video" || p.video.maxImagesFor("reference_to_video") != 7 {
			t.Fatal(k, "cast references were dropped")
		}
	}
	cat, err := s.ModelCatalogForUser(actor, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Channels) != 1 || len(cat.Channels[0].Models) != 11 {
		t.Fatalf("catalog channels=%d models=%d", len(cat.Channels), len(cat.Models))
	}
}

func TestStudioToolVariants(t *testing.T) {
	for _, raw := range []string{`{"function":"canvas_apply_ops","arguments":{"ops":[]}}`, `{"name":"canvas_apply_ops","arguments":{"ops":[]}}`} {
		name, args, err := studioParseTool(raw)
		if err != nil || name != "canvas_apply_ops" || args["ops"] == nil {
			t.Fatalf("%s: %v", raw, err)
		}
	}
	for _, raw := range []string{`{"name":"a","function":"b","arguments":{}}`, `{"function":"a","arguments":null}`, `{"arguments":{}}`} {
		if _, _, err := studioParseTool(raw); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
}

func TestStudioTwoPassResolution(t *testing.T) {
	for k, f := range studioFlows() {
		req := studioRequest(k, f)
		if req.Capability != "video" {
			continue
		}
		profile := req.CapabilityConfig.Video
		for _, q := range []string{"1080p", "1440p"} {
			if slices.Contains(profile.Resolutions, q) != (k == "ahab-video-1") {
				t.Fatal(k, profile.Resolutions)
			}
		}
		in := canvasGenerationInput{Mode: "video", Prompt: "Daisy"}
		in.Config.VideoSeconds = "5"
		for _, tc := range []struct {
			tier, ratio   string
			width, height int
		}{
			{"1080p", "16:9", 1920, 1080}, {"1080", "9:16", 1080, 1920},
			{"1080p", "1:1", 1080, 1080}, {"1080p", "4:3", 1440, 1080},
			{"1440p", "16:9", 2560, 1440}, {"2K", "3:4", 1440, 1920},
		} {
			in.Config.Size, in.Config.VQuality = tc.ratio, tc.tier
			g, err := studioBuild(f, k, in, []string{"daisy.png"})
			if k != "ahab-video-1" {
				if err == nil {
					t.Fatal(k, "accepted", tc)
				}
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			v, out := g["20"].Inputs, g["29"].Inputs
			w, h := (tc.width+31)/32*32, (tc.height+31)/32*32
			if v["width"] != w || v["height"] != h || out["audio"] == nil {
				t.Fatal(tc, v, out)
			}
			crop := g["crop"].Inputs
			if w == tc.width && h == tc.height {
				if crop != nil {
					t.Fatal(tc, "unexpected crop")
				}
			} else if g["crop"].Class != "ImageCrop" || crop["width"] != tc.width || crop["height"] != tc.height ||
				crop["x"] != (w-tc.width)/2 || crop["y"] != (h-tc.height)/2 || crop["image"] == nil || out["images"].([]any)[0] != "crop" {
				t.Fatal(tc, crop, out)
			}
		}
	}
}

func TestStudioGraphOptions(t *testing.T) {
	for k, f := range studioFlows() {
		if len(k) < 11 || k[:11] != "ahab-video-" {
			continue
		}
		cap := studioRequest(k, f).CapabilityConfig.Video
		if !cap.GenerateAudio.Supported || !cap.GenerateAudio.Default {
			t.Fatal(k)
		}
		in := canvasGenerationInput{Mode: "video", Prompt: "A single daisy"}
		in.Config.Size = "9:16"
		in.Config.VQuality = "480p"
		in.Config.VideoSeconds = "5"
		in.Config.VideoGenerateAudio = "false"
		g, err := studioBuild(f, k, in, []string{"daisy.png"})
		if err != nil {
			t.Fatal(k, err)
		}
		in.Config.VideoGenerateAudio = "true"
		voiced, err := studioBuild(f, k, in, []string{"daisy.png"})
		if err != nil {
			t.Fatal(k, err)
		}
		for _, n := range voiced {
			if n.Class == "CreateVideo" && n.Inputs["audio"] == nil {
				t.Fatal("audio output is missing", k)
			}
		}
		var gen, save bool
		for _, n := range g {
			v := n.Inputs
			switch n.Class {
			case "MiniMaxH3ReferenceToVideo", "MiniMaxH3ImageToVideo", "ImageScale":
				if v["width"] != 480 || v["height"] != 864 {
					t.Fatal(k, v["width"], v["height"])
				}
				if n.Class != "ImageScale" {
					gen = true
					if v["length"] != 124 {
						t.Fatal(k, v["length"])
					}
				}
			case "CreateVideo":
				save = true
				if _, ok := v["audio"]; ok {
					t.Fatal("silent output has audio", k)
				}
			}
		}
		if !gen || !save {
			t.Fatal("incomplete video graph", k)
		}
	}
	in := canvasGenerationInput{Mode: "image"}
	in.Config.Size = "16:9"
	in.Config.ImageResolution = "1.5k"
	if w, h := studioDimensions(nil, in); w != 1536 || h != 864 {
		t.Fatal(w, h)
	}
}

func TestStudioNestedToolCalls(t *testing.T) {
	for _, raw := range []string{`{"function":{"arguments":{"mode":"image"},"name":"generate_media"}}`, `{"type":"function","function":{"name":"generate_media","arguments":"{\"mode\":\"image\"}"}}`} {
		name, args, err := studioParseTool(raw)
		if err != nil || name != "generate_media" || args["mode"] != "image" {
			t.Fatal(raw, err)
		}
	}
	for _, raw := range []string{`{"name":"canvas_apply_ops","function":{"name":"generate_media","arguments":{}}}`, `{"function":{"name":"generate_media","arguments":{}},"arguments":{}}`, `{"name":"x","arguments":[]}`} {
		if _, _, err := studioParseTool(raw); err == nil {
			t.Fatal(raw)
		}
	}
}

func TestStudioToolProtocol(t *testing.T) {
	in := canvasGenerationInput{Mode: "text", AgentRequests: &agentToolRequests{Canonical: &canonicalAgentRequest{}}}
	for _, txt := range []string{`<tool_call><function{"name":"x","arguments":{}</tool_call>`, `<tool_call>{"name":"x","arguments":{}}</tool_call><tool_call>`, `<tool_call>{"name":"x","arguments":{}}</tool_call>`} {
		if _, err := studioTextResult(in, txt); err == nil {
			t.Fatal("unexpected action", txt)
		}
	}
}

func TestStudioImageMatrix(t *testing.T) {
	for key, flow := range studioFlows() {
		if flowKey := studioRequest(key, flow); flowKey.Capability != "image" {
			continue
		}
		req := studioRequest(key, flow)
		cfg, err := NormalizeModelCapabilityConfigForModel(req.Capability, req.Protocol, req.ProviderModelKey, req.CapabilityConfig)
		if err != nil {
			t.Fatal(key, err)
		}
		im := cfg.Image
		if len(im.Size.Presets) != 15 || imageSizePresetMissing(im, req.Protocol) {
			t.Fatal(key, "incomplete image size matrix")
		}
		for _, preset := range im.Size.Presets {
			in := canvasGenerationInput{Mode: "image"}
			in.Config.Size = preset.Ratio
			in.Config.ImageResolution = preset.Tier
			w, h := studioDimensions(nil, in)
			if w != preset.Width || h != preset.Height || w%16 != 0 || h%16 != 0 {
				t.Fatal(key, preset, w, h)
			}
		}
	}
}

func TestStudioDramaMediaReferences(t *testing.T) {
	for key, flow := range studioFlows() {
		req := studioRequest(key, flow)
		if req.Capability != "video" {
			continue
		}
		cfg, err := NormalizeModelCapabilityConfigForModel(req.Capability, req.Protocol, req.ProviderModelKey, req.CapabilityConfig)
		if err != nil {
			t.Fatal(key, err)
		}
		v := cfg.Video
		profile := dramaVideoProfile{Operations: v.Operations}
		if !profile.supports("reference_to_video") || v.maxImagesFor("reference_to_video") != 7 {
			t.Fatal(key, v.Operations, v.maxImagesFor("reference_to_video"))
		}
		in := canvasGenerationInput{Mode: "video", Prompt: "人物与场景"}
		graph, err := studioBuild(flow, key, in, []string{"actor.png", "scene.png"})
		if err != nil {
			t.Fatal(err)
		}
		attached := false
		for _, n := range graph {
			if n.Class == "MiniMaxH3ReferenceToVideo" {
				attached = n.Inputs["ref_images.ref_image_0"] != nil && n.Inputs["ref_images.ref_image_1"] != nil
			}
		}
		if !attached {
			t.Fatal(key, "missing references")
		}
	}
}
