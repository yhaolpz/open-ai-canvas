package app

import (
	"context"
	"fmt"
	"strings"
	"yingce/backend/internal/model"
	"yingce/backend/internal/prompts"
)

// Preserve the caller's output contract. Storyboard tasks and an ordinary
// assistant conversation use the same local language model.
func (s *Service) applyStudioSystemPrompt(ctx context.Context, userID string, in *canvasGenerationInput) error {
	var op string
	switch {
	case in.Mode == "video" && studioConvertH3(*in):
		op = prompts.OperationStudioH3System
	case studioStoryboardTask(ctx, *in):
		op = prompts.OperationStudioBoardSystem
	default:
		return nil
	}
	compiled, err := s.compilePrompt(userID, op, nil)
	if err != nil {
		return fmt.Errorf("读取工作流提示词偏好失败：%w", err)
	}
	in.studioSystem = compiled.Content
	if op == prompts.OperationStudioBoardSystem {
		in.studioSystem += "\n\n请严格遵循任务消息中规定的 JSON 根结构、字段和时长。只返回所需的 JSON，不加解释。"
	}
	return nil
}

// The canvas submits a storyboard operation with its own schema. Do not set
// promptTemplateOperation on that path: it would replace the user's script.
func studioStoryboardTask(ctx context.Context, in canvasGenerationInput) bool {
	if in.Mode != "text" || in.AgentRequests != nil {
		return false
	}
	task, _ := ctx.Value(mediaExecutionTaskKey{}).(model.Task)
	if cloudAgentModelOperation(&task) {
		return false
	}
	return task.Operation == "storyboard" || metadataString(in.Metadata, "studioOperation") == "storyboard" || metadataString(in.Metadata, "dramaJobKind") == model.DramaJobScript || metadataString(in.Metadata, "promptTemplateOperation") == promptOperationStoryboardPlan
}

func studioConvertH3(in canvasGenerationInput) bool {
	if o := in.Config.StudioVideo; o != nil && fmt.Sprintf("ahab-video-%d", o.Flow) == providerChannelModelKey(in.Config) {
		if o.PromptMode == "h3" {
			return false
		}
		if o.PromptMode == "natural" || o.Optimize {
			return true
		}
	}
	// Already structured prompts from storyboard automation and old projects.
	text := strings.ToLower(in.Prompt)
	return !(strings.Contains(text, "[shot 1]") && (strings.Contains(text, "subject_definitions:") || strings.Contains(text, "visual_description:")))
}
