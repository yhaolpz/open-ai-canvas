package app

import (
	"strings"
	"testing"
	"unicode/utf8"

	"yingce/backend/internal/model"
	"yingce/backend/internal/production"
)

func TestDramaScriptBatchLimitsAndOrder(t *testing.T) {
	const limit = production.ScriptSourceChapterRunes
	a := strings.Repeat("甲", limit-30) + "。\n" + strings.Repeat("𠮷", limit+3)
	b := strings.Repeat("乙", limit)
	chapters := []production.Chapter{{ID: "a", Index: 1, Text: a}, {ID: "b", Index: 2, Text: b}}
	var restored string
	for _, batch := range dramaScriptBatches(chapters) {
		if !dramaPlanBatchFits(batch) {
			t.Fatal("overlong batch")
		}
		for _, ch := range batch {
			if ch.ID != chapters[ch.Index-1].ID {
				t.Fatal("chapter ID changed")
			}
			restored += ch.Text
		}
	}
	if restored != a+b {
		t.Fatal("source lost, duplicated or reordered")
	}
	if got := dramaScriptBatches(chapters[1:]); len(got) != 1 || got[0][0] != chapters[1] {
		t.Fatal("single chunk at the limit changed")
	}
}

func dramaEditedLongChapter(t *testing.T, mode string) (*Service, *fakeDramaBackend, string) {
	t.Helper()
	svc, fake := newDramaTestService(t)
	settings := DramaSettings{ReviewMode: DramaReviewAuto, MediaMode: DramaMediaManual, Models: fakeDramaModels, EpisodeMode: mode, ChaptersPerEpisode: 2}
	settings.EpisodeSeconds = 60
	summary, err := svc.CreateDrama("usr-drama", CreateDramaRequest{Name: "旧集", Settings: settings, Start: true, Chapters: []DramaChapterInput{{Title: "第一章", Text: "首章"}, {Title: "第二章", Text: "末章原文"}}})
	if err != nil {
		t.Fatal(err)
	}
	id := summary.Project.ID
	chapters, err := svc.repo.DramaChapterOutline(id)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Repeat("𠮷", 12000) + strings.Repeat("霜", 12000) + "长章末尾"
	if err := fake.db.Model(&model.ProjectUnit{}).Where("id = ?", chapters[0].ID).Updates(map[string]any{"source_text": text, "word_count": utf8.RuneCountInString(text)}).Error; err != nil {
		t.Fatal(err)
	}
	return svc, fake, id
}

func TestDramaScriptBatchExistingMergedEpisode(t *testing.T) {
	svc, fake, id := dramaEditedLongChapter(t, DramaEpisodeModeChapter)
	runDramaTicks(t, svc, id, 3)
	episodes, err := svc.repo.DramaEpisodes(id)
	if err != nil || len(episodes) != 1 {
		t.Fatalf("existing episode split: %d %v", len(episodes), err)
	}
	if shots, err := svc.repo.DramaShots(episodes[0].ID); err != nil || len(shots) != 0 {
		t.Fatalf("partial shots published: %d %v", len(shots), err)
	}
	runDramaTicks(t, svc, id, 6)
	var prompts []string
	for _, req := range fake.requests {
		if strings.Contains(req.Prompt, "【分段改编】") {
			prompts = append(prompts, req.Prompt)
		}
	}
	if len(prompts) != 3 || strings.Count(prompts[0], "𠮷") != 12000 || strings.Count(prompts[1], "霜") != 12000 || !strings.Contains(prompts[2], "长章末尾") || !strings.Contains(prompts[2], "末章原文") {
		t.Fatalf("incomplete source: %d script requests, calls=%v", len(prompts), fake.byKind)
	}
	if shots, err := svc.repo.DramaShots(episodes[0].ID); err != nil || len(shots) != 6 {
		t.Fatalf("expected two shots per source batch, found %d %v", len(shots), err)
	}
}

func TestDramaScriptBatchAutoPlanLongThenShort(t *testing.T) {
	svc, fake, id := dramaEditedLongChapter(t, DramaEpisodeModeAuto)
	runDramaTicks(t, svc, id, 9)
	p, err := svc.repo.DramaProduction(id)
	if err != nil {
		t.Fatal(err)
	}
	if !p.PlanDone || p.PlanCursor != 2 || fake.byKind["plan"] != 1 {
		t.Fatalf("cursor=%d done=%v reason=%s calls=%v", p.PlanCursor, p.PlanDone, p.PauseReason, fake.byKind)
	}
	episodes, err := svc.repo.DramaEpisodes(id)
	if err != nil || len(episodes) != 2 || len(decodeStringList(episodes[0].ChapterIDsJSON)) != 1 {
		t.Fatalf("expected two independent episodes, got %d %v", len(episodes), err)
	}
}

func TestDramaScriptBatchRejectMixedSources(t *testing.T) {
	svc, fake, id := dramaEditedLongChapter(t, DramaEpisodeModeChapter)
	for i := 0; i < 5 && fake.byKind["script"] < 2; i++ {
		runDramaTicks(t, svc, id, 1)
	}
	if fake.byKind["script"] != 2 {
		t.Fatalf("second script task was not submitted: %v", fake.byKind)
	}
	chapters, err := svc.repo.DramaChapterOutline(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := fake.db.Model(&model.ProjectUnit{}).Where("id = ?", chapters[1].ID).Update("source_text", "新版原文").Error; err != nil {
		t.Fatal(err)
	}
	runDramaTicks(t, svc, id, 1)
	episodes, err := svc.repo.DramaEpisodes(id)
	if err != nil || len(episodes) != 1 || !strings.Contains(episodes[0].Error, "原文已修改") {
		t.Fatalf("missing stale-source error: %d episodes %v", len(episodes), err)
	}
	if shots, err := svc.repo.DramaShots(episodes[0].ID); err != nil || len(shots) != 0 {
		t.Fatalf("stale shots published: %d %v", len(shots), err)
	}
}
