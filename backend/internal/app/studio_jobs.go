package app

import (
	"context"
	"crypto/rand"
	"fmt"
	"yingce/backend/internal/model"
)

// The compact Comfy jobs list omits extra_data. A UUIDv8 namespace carries only
// the public operation code, with 90 random bits per submission. Keep codes
// stable and append new ones at the end in studio-jobs.js as well.
var studioJobNames = []string{"助手内部推理", "文本生成", "分镜规划", "H3提示词", "剧本规划", "分集规划", "角色与场景提取", "分镜修订", "提示词优化", "技能编写", "视频生成二采", "视频生成极速-pi", "视频生成极速-Pika", "视频生成一采", "视频生成低显存", "文生图", "文生图Turbo", "图像编辑", "图像编辑Turbo", "文生音乐", "音色克隆", "角色四视图"}

func studioJobCode(ctx context.Context, in canvasGenerationInput, graph studioGraph) int {
	task, _ := ctx.Value(mediaExecutionTaskKey{}).(model.Task)
	if in.Mode == "text" {
		if in.AgentRequests != nil || cloudAgentModelOperation(&task) {
			return 0
		}
		switch metadataString(in.Metadata, "dramaJobKind") {
		case model.DramaJobPlan:
			return 5
		case model.DramaJobBible, model.DramaJobCastExtract:
			return 6
		case model.DramaJobScript:
			return 2
		case model.DramaJobSegmentPrompt:
			return 3
		}
		switch metadataString(in.Metadata, "promptTemplateOperation") {
		case promptOperationStoryboardPlan:
			return 2
		case promptOperationStoryboardVideo:
			return 3
		case promptOperationShortDramaOutline:
			return 4
		case promptOperationCharacterExtract, promptOperationChapterAssetsExtract:
			return 6
		case promptOperationStoryboardRepair:
			return 7
		case promptOperationSkillDraft:
			return 9
		}
		return 1
	}
	if metadataString(in.Metadata, "promptTemplateOperation") == promptOperationCharacterTurnaround {
		return 21
	}
	key := providerChannelModelKey(in.Config)
	if key == "ahab-video-2" {
		if graph["61"].Inputs["adapter_name"] != nil {
			return 11
		}
		return 12
	}
	codes := map[string]int{"ahab-video-1": 10, "ahab-video-3": 13, "ahab-video-4": 14, "ahab-image-1": 15, "ahab-image-2": 16, "ahab-image-3": 17, "ahab-image-4": 18, "ahab-audio-1": 19, "ahab-audio-2": 20}
	if n, ok := codes[key]; ok {
		return n
	}
	return 1
}
func studioSubmission(ctx context.Context, graph studioGraph, in canvasGenerationInput) map[string]any {
	code := studioJobCode(ctx, in, graph)
	title := "创作台--" + studioJobNames[code]
	var r [12]byte
	rand.Read(r[:])
	r[2] = (r[2] & 15) | 128
	r[4] = (r[4] & 63) | 128
	id := fmt.Sprintf("a4ab91%02x-%x-%x-%x-%x", code, r[:2], r[2:4], r[4:6], r[6:])
	for _, n := range graph {
		switch n.Class {
		case "SaveImage", "SaveAudioAdvanced", "SaveVideo":
			if n.Inputs != nil {
				n.Inputs["filename_prefix"] = "Ahab/" + title
			}
		}
	}
	return map[string]any{"prompt_id": id, "prompt": graph, "client_id": newID(), "extra_data": map[string]any{"ahab_studio": map[string]any{"title": title, "internal": code == 0}}}
}
