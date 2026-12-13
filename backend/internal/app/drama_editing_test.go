package app

import (
	"strings"
	"testing"

	agenttool "yingce/backend/internal/agent/tool"
	"yingce/backend/internal/production"
)

func TestDramaInsertLongSourceKeepsOrderAndExistingEpisodes(t *testing.T) {
	s, fake := newDramaTestService(t)
	start, err := s.CreateDrama("usr-drama", CreateDramaRequest{
		Name: "插入长剧本", SourceFormat: production.SourceScript,
		Chapters: []DramaChapterInput{{Text: "开头"}, {Text: "结局"}},
		Settings: DramaSettings{Models: fakeDramaModels, MediaMode: DramaMediaManual},
	})
	if err != nil {
		t.Fatal(err)
	}
	id := start.Project.ID
	text := strings.Repeat("甲：𠮷，你来了。\n乙：是的。\n", 2000) + "甲：结束。"
	detail, err := s.AddDramaEpisode("usr-drama", id, AddDramaEpisodeRequest{
		SourceFormat: production.SourceScript, Title: "雨夜", Text: text,
		AnchorEpisodeID: start.Episodes[0].ID, Position: "after",
	})
	if err != nil {
		t.Fatal(err)
	}
	episodes, err := s.repo.DramaEpisodes(id)
	if err != nil || len(episodes) < 5 || episodes[0].ID != start.Episodes[0].ID || episodes[len(episodes)-1].ID != start.Episodes[1].ID || episodes[1].ID != detail.Episode.ID {
		t.Fatalf("unexpected split or order: %d episodes, %v", len(episodes), err)
	}
	var joined strings.Builder
	for i, episode := range episodes[1 : len(episodes)-1] {
		chapters, err := s.repo.DramaChaptersByIDs(id, decodeStringList(episode.ChapterIDsJSON))
		if err != nil || len(chapters) != 1 || chapters[0].Position != i+1 || chapters[0].WordCount > production.ScriptSourceChapterRunes || episode.Number != i+2 || episode.SourceFormat != production.SourceScript {
			t.Fatalf("split segment %d not ready: %v", i, err)
		}
		joined.WriteString(chapters[0].SourceText)
	}
	if joined.String() != text || len(fake.requests) != 0 {
		t.Fatal("lost source text or started generation during import")
	}
	if _, err = s.AddDramaEpisode("usr-drama", id, AddDramaEpisodeRequest{Text: strings.Repeat("甲", 90_000)}); err == nil || !strings.Contains(err.Error(), "10 万字") {
		t.Fatalf("expected project limit: %v", err)
	}
	if after, err := s.repo.DramaEpisodes(id); err != nil || len(after) != len(episodes) {
		t.Fatal("rejected addition changed the project")
	}
}

func TestCloudAgentDramaLongEpisodeAndEdit(t *testing.T) {
	s, _, page := cloudAgentDramaPageFixture(t)
	text := strings.Repeat("甲", 12_000) + "乙"
	call := cloudAgentStoryboardCall(t, agenttool.DramaEpisodeCreate, "long", map[string]any{"text": text, "sourceFormat": "novel"})
	preview, err := previewCloudAgentDramaEpisodeCreate(s.repo, "user", page, call, s)
	if err != nil || !strings.Contains(preview.Description, "自动拆分") {
		t.Fatalf("missing split preview: %s, %v", preview.Description, err)
	}
	created, err := applyCloudAgentDramaEpisodeCreate(s.repo, "user", page, call, s)
	if err != nil {
		t.Fatal(err)
	}
	page.EpisodeID = created.(map[string]any)["episodeId"].(string)
	page.ShotID = ""
	ep, err := s.repo.DramaEpisode(page.ProjectID, page.EpisodeID)
	if err != nil {
		t.Fatal(err)
	}
	chapterID := decodeStringList(ep.ChapterIDsJSON)[0]
	update := cloudAgentStoryboardCall(t, agenttool.DramaChapterUpdate, "long-edit", map[string]any{"chapterId": chapterID, "text": text + "丙"})
	if _, err := applyCloudAgentDramaChapterUpdate(s.repo, "user", page, update, s); err != nil {
		t.Fatal(err)
	}
	chapter, err := s.repo.ProjectUnit(page.ProjectID, chapterID)
	if err != nil || chapter.SourceText != text+"丙" {
		t.Fatalf("edited chapter was truncated: %v", err)
	}
}
