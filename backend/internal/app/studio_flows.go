package app

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"yingce/backend/internal/model"
)

// Only reviewed API graphs are executable. Canvas documents contain example
// media, UI widgets and disabled branches that must not be sent to /prompt.
//
//go:embed studio_flows.json
var studioFlowTemplates []byte

const studioChannelID = "ahab-comfy"
const studioInternalURL = "studio://comfyui"

type studioFlow struct {
	File  string
	Graph json.RawMessage
	Pika  json.RawMessage
}

func studioFlows() map[string]studioFlow {
	var flows map[string]studioFlow
	if err := json.Unmarshal(studioFlowTemplates, &flows); err != nil {
		panic(err)
	}
	return flows
}
func (f studioFlow) title() string {
	if strings.HasSuffix(f.File, ".gguf") {
		return "Qwen3.8 27B"
	}
	_, title, _ := strings.Cut(f.File, ". ")
	return strings.TrimSuffix(title, ".app.json")
}
func studioRequest(key string, f studioFlow) ChannelModelRequest {
	r := ChannelModelRequest{ModelKey: key, ProviderModelKey: key, DisplayName: f.title(), ChannelLabel: "镜像工作流", BillingMode: "fixed_request", PriceConfigured: true}
	switch {
	case strings.HasPrefix(key, "ahab-video"):
		r.Capability = "video"
		r.Protocol = "newapi"
	case strings.HasPrefix(key, "ahab-audio"):
		r.Capability = "audio"
		r.Protocol = "openai-audio"
		if key == "ahab-audio-2" {
			r.Description = "连接一段已获授权的参考音频，输入要朗读的文字"
		} else {
			r.Description = "描述音乐风格、乐器与节奏，可附歌词"
		}
	case strings.HasPrefix(key, "ahab-image"):
		r.Capability = "image"
		r.Protocol = "openai-image"
	default:
		r.Capability = "text"
		r.Protocol = "chat-completion"
	}
	c := DefaultModelCapabilityConfigForModel(r.Protocol, key)
	r.CapabilityConfig = c
	if c == nil {
		return r
	}
	if v := c.Video; v != nil {
		v.Duration = VideoDurationConfig{Selection: "enum", Values: []int{5, 10, 15}, Default: 15}
		v.Ratios = []string{"16:9", "9:16", "1:1"}
		v.DefaultRatio = "16:9"
		// H3 encodes in 32-pixel steps. Expose real sizes, not the generic provider's 4K menu.
		v.Resolutions = []string{"480p", "608p", "768p"}
		v.DefaultResolution = "608p"
		if key == "ahab-video-1" {
			v.Resolutions = append(v.Resolutions, "1080p", "1440p")
		}
		if key == "ahab-video-3" {
			v.DefaultResolution = "768p"
		}
		if key == "ahab-video-4" {
			v.Resolutions = []string{"352p", "480p"}
			v.DefaultResolution = "352p"
		}
		v.GenerateAudio = VideoBooleanConfig{Supported: true, Default: true}
		v.Watermark = VideoBooleanConfig{}

		// Drama only sends cast and scene assets for reference_to_video.
		v.Operations = []string{"text_to_video", "image_to_video", "reference_to_video"}
		v.References.MinImages = 0
		v.References.MaxImages = 7
		v.References.MaxVideos = 0
		v.References.MaxAudios = 0
		if strings.HasPrefix(key, "ahab-video-") {
			v.References.MaxAudios = 3
			v.References.MaxVideos = 3
			v.Ratios = append(v.Ratios, "4:3", "3:4")
			v.DefaultOperation = "text_to_video"
		}
	}
	if im := c.Image; im != nil {
		im.References.MaskSupported = false
		im.MaxOutputs = 1
		im.Parameters = nil
		im.Size = ImageSizeConfig{Parameter: "aspect_ratio", Default: "1:1", DefaultTier: "1k", Values: []string{"1:1", "9:16", "16:9", "3:4", "4:3"}}
		im.Resolution = ImageResolutionConfig{Supported: true, Values: []string{"1k", "1.5k", "2k"}, Default: "1k"}
		im.Quality.Supported = false
		im.TransparentBackground.Supported = false
		// Derive the advertised matrix from the executor, including portrait dimensions.
		for _, tier := range im.Resolution.Values {
			for _, ratio := range im.Size.Values {
				input := canvasGenerationInput{Mode: "image"}
				input.Config.Size, input.Config.ImageResolution = ratio, tier
				w, h := studioDimensions(nil, input)
				im.Size.Presets = append(im.Size.Presets, ImageSizePreset{Tier: tier, Ratio: ratio, Size: fmt.Sprintf("%dx%d", w, h), Width: w, Height: h})
			}
		}
		im.References.MaxImages = 0
		if strings.Contains(f.File, "图像编辑") {
			im.References.MaxImages = 4
			r.Description = "请连接 1 至 4 张参考图"
		}
	}
	if t := c.Text; t != nil {
		stream := false
		t.Streaming = &stream
		t.ContextWindowTokens = 32768
		t.MaxOutputTokens = 4096
	}
	return r
}

var studioFlowSync sync.Mutex

func (s *Service) SyncStudioWorkflows(ctx context.Context, actor *model.User) error {
	if os.Getenv("AHAB_COMFYUI_URL") == "" {
		return nil
	}
	if err := s.repo.RecordWorkflowSuccesses(studioChannelID, "", time.Now().AddDate(0, 0, -7)); err != nil {
		log.Printf("studio availability backfill failed: %v", err)
	}
	_, err := s.StudioCatalog(ctx, actor)
	return err
}

func (s *Service) syncStudioCatalog(actor *model.User, c *StudioCatalog) error {
	if c.Endpoint == "" {
		return nil
	}
	studioFlowSync.Lock()
	defer studioFlowSync.Unlock()
	known := map[string]bool{}
	for _, dir := range []string{"workflows", "LLM"} {
		for _, file := range c.Entries[dir] {
			known[path.Base(file)] = true
		}
	}
	flows := studioFlows()
	keys := []string{}
	for key, f := range flows {
		if known[f.File] && (key != "ahab-qwen38" || known["Qwen3.8-mmproj-BF16.gguf"]) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	channels, err := s.repo.SystemChannels(true)
	if err != nil {
		return err
	}
	exists := false
	for _, ch := range channels {
		if ch.ID == studioChannelID {
			exists = true
			break
		}
	}
	if !exists {
		if len(keys) == 0 {
			return nil
		}
		ch := model.ModelChannel{ID: studioChannelID, UserID: actor.ID, Scope: model.ChannelScopeSystem, Enabled: true, Name: "镜像工作流", APIFormat: "openai", ConcurrencyLimit: 1, BaseURL: studioInternalURL, APIKey: "internal", HeadersJSON: "[]", ModelsJSON: "[]"}
		if err := s.encryptSystemChannelSecrets(&ch); err != nil {
			return err
		}
		if err := s.saveChannelWithMediaTransport(&ch, actor.ID, nil, true); err != nil {
			return err
		}
	}
	existing, err := s.repo.ChannelModels(studioChannelID, true)
	if err != nil {
		return err
	}
	rows := map[string]model.ChannelModel{}
	for _, m := range existing {
		rows[m.ModelKey] = m
	}
	// Never remove a registration because a mount or ComfyUI is starting.
	for _, key := range keys {
		req := studioRequest(key, flows[key])
		id := ""
		if old, ok := rows[key]; ok {
			// Existing images may contain an older snapshot of the workflow capabilities.
			// Compare the same normalized data that SaveAdminChannelModel stores.
			cfg, err := NormalizeModelCapabilityConfigForModel(req.Capability, req.Protocol, req.ProviderModelKey, req.CapabilityConfig)
			if err != nil {
				return fmt.Errorf("%s: %w", key, err)
			}
			encoded, err := json.Marshal(cfg)
			if err != nil {
				return err
			}
			if old.CapabilityConfigJSON == string(encoded) {
				continue
			}
			id = old.ID
			req.ExpectedUpdatedAt = old.UpdatedAt
			req.ExpectedPriceVersion = old.PriceVersion
		}
		if _, err := s.SaveAdminChannelModel(actor, studioChannelID, id, req); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		s.invalidateRouteCatalog()
	}
	return nil
}
