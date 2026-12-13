package app

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"yingce/backend/internal/model"
	"yingce/backend/internal/production"

	"gorm.io/gorm"
)

// 长集复用原有作业。只持久化原文指纹和已验证的任务 ID，末段完成后一次写入分镜。
type dramaScriptBatchProgress struct {
	Source string   `json:"source"`
	Count  int      `json:"count"`
	Tasks  []string `json:"tasks,omitempty"`
}

func dramaScriptSourceHash(chapters []production.Chapter) string {
	raw, _ := json.Marshal(chapters)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

func dramaPlanBatchFits(chapters []production.Chapter) bool {
	n := 0
	for _, chapter := range chapters {
		n += utf8.RuneCountInString(chapter.Text)
	}
	return n <= dramaPlanBatchRunes
}

func dramaScriptBatches(chapters []production.Chapter) [][]production.Chapter {
	if dramaPlanBatchFits(chapters) {
		return [][]production.Chapter{chapters}
	}
	var batches [][]production.Chapter
	used := 0
	for _, chapter := range chapters {
		for _, text := range splitDramaSourceText(chapter.Text) {
			n := utf8.RuneCountInString(text)
			if len(batches) == 0 || used+n > dramaPlanBatchRunes {
				batches = append(batches, nil)
				used = 0
			}
			chapter.Text = text
			i := len(batches) - 1
			batches[i] = append(batches[i], chapter)
			used += n
		}
	}
	return batches
}

func (r *dramaRun) queueNextScriptBatch(job *model.DramaJob, taskID string, payload dramaRevisionPayload) error {
	payload.ScriptBatch.Tasks = append(payload.ScriptBatch.Tasks, taskID)
	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	next := *job
	next.PayloadJSON = string(encoded)
	next.Status, next.TaskID, next.CostMicrocredits = model.DramaJobQueued, "", 0
	if err := r.s.repo.BindDramaJobTask(&next, job.Status, taskID); err != nil {
		return &dramaSyncDeferred{err: err}
	}
	*job = next
	return nil
}

func (r *dramaRun) joinScriptBatches(taskIDs []string, last []production.ScriptShot, lastCast []production.ScriptCast, lastInfo production.ScriptEpisode) ([]production.ScriptShot, []production.ScriptCast, production.ScriptEpisode, error) {
	var shots []production.ScriptShot
	var cast []production.ScriptCast
	var synopses []string
	for i, id := range taskIDs {
		task, err := r.s.repo.TaskForUser(r.project.UserID, id)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, lastInfo, &dramaResultIssue{message: "前段改编任务已删除，请重新改编本集"}
		}
		if err != nil {
			return nil, nil, lastInfo, &dramaSyncDeferred{err: err}
		}
		text, err := dramaTaskText(task)
		if err != nil {
			return nil, nil, lastInfo, err
		}
		part, err := production.ParseScript(text)
		if err != nil {
			return nil, nil, lastInfo, fmt.Errorf("第 %d 段分镜脚本解析失败：%w", i+1, err)
		}
		shots = append(shots, part...)
		cast = append(cast, production.ParseScriptCast(text)...)
		info := production.ParseScriptEpisode(text)
		if i == 0 && info.Hook != "" {
			lastInfo.Hook = info.Hook
		}
		if info.Synopsis != "" {
			synopses = append(synopses, info.Synopsis)
		}
	}
	lastInfo.Synopsis = strings.TrimSpace(strings.Join(append(synopses, lastInfo.Synopsis), "\n"))
	return append(shots, last...), append(cast, lastCast...), lastInfo, nil
}
