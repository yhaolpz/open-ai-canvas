package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"yingce/backend/internal/model"
)

// The opt-in runner supplies official example briefs. Build them through the
// production defaults in an isolated database, then keep only the text path.
// Neither this test nor a normal go test invocation submits GPU jobs.
func TestStudioH3BenchmarkGraphs(t *testing.T) {
	dir := os.Getenv("STUDIO_H3_BENCH_DIR")
	if dir == "" {
		t.Skip("run scripts/check_studio_h3.py for the MiniMax conversion benchmark")
	}
	var cases map[string]struct {
		Prompt         string
		Seconds        int
		Roles          []string
		Videos, Audios int
	}
	data, err := os.ReadFile(filepath.Join(dir, "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	s, db := newChannelModelTestService(t)
	if err := db.AutoMigrate(&model.PromptTemplate{}, &model.UserPromptCustomization{}); err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureDefaultPromptTemplates(); err != nil {
		t.Fatal(err)
	}
	graphs := map[string]studioGraph{}
	for name, c := range cases {
		const key = "ahab-video-1"
		in := canvasGenerationInput{Mode: "video", Prompt: c.Prompt, Config: providerConfig{Model: key, VideoSeconds: strconv.Itoa(c.Seconds), StudioVideo: &studioVideoOptions{Flow: 1, PromptMode: "natural"}}}
		var paths []string
		for i, role := range c.Roles {
			in.ReferenceImages = append(in.ReferenceImages, providerMedia{Role: role})
			paths = append(paths, strconv.Itoa(i)+".png")
		}
		for i := 0; i < c.Videos; i++ {
			in.ReferenceVideos = append(in.ReferenceVideos, providerMedia{})
			paths = append(paths, strconv.Itoa(i)+".mp4")
		}
		for i := 0; i < c.Audios; i++ {
			in.ReferenceAudios = append(in.ReferenceAudios, providerMedia{})
			paths = append(paths, strconv.Itoa(i)+".wav")
		}
		if err := s.applyStudioSystemPrompt(context.Background(), "h3-gate", &in); err != nil {
			t.Fatal(name, err)
		}
		g, err := studioBuild(studioFlows()[key], key, in, paths)
		if err != nil {
			t.Fatal(name, err)
		}
		out := studioGraph{}
		for _, id := range []string{"qwen", "optimize", "h3prompt"} {
			if _, ok := g[id]; !ok {
				t.Fatalf("%s: missing %s", name, id)
			}
			out[id] = g[id]
		}
		out.attach("raw", "PreviewAny", sv{"source": wire("optimize", 0)})
		out.attach("final", "PreviewAny", sv{"source": wire("h3prompt", 0)})
		graphs[name] = out
	}
	data, err = json.Marshal(graphs)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "graphs.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
}
