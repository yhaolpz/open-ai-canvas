package app

import (
	"slices"
	"strings"
	"testing"

	"yingce/backend/internal/model"
)

func TestDramaSourceLimit(t *testing.T) {
	svc, fake := newDramaTestService(t)
	requireLimit := func(err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "10 万字") {
			t.Fatalf("expected 100000 character limit, got %v", err)
		}
	}
	for _, format := range []string{"novel", "script"} {
		text := strings.Repeat("甲", 9999) + "𠮷"
		chapters := make([]DramaChapterInput, 10)
		for i := range chapters {
			chapters[i].Text = text
		}
		req := CreateDramaRequest{Name: format, SourceFormat: format, Chapters: chapters, SelectedChapters: []int{0},
			Settings: DramaSettings{Models: fakeDramaModels, EpisodeMode: DramaEpisodeModeChapter, ChaptersPerEpisode: 1, MediaMode: DramaMediaManual}}
		summary, err := svc.CreateDrama("usr-drama", req)
		if err != nil {
			t.Fatal(err)
		}
		if summary.Production.WordCount != 10000 || summary.Production.ReservedWordCount != 90000 {
			t.Fatal("incorrect character count")
		}
		id := summary.Project.ID
		req.Chapters[9].Text += "乙"
		_, err = svc.prepareDramaCreation("usr-drama", id, req)
		requireLimit(err)
		_, err = svc.AddDramaEpisode("usr-drama", id, AddDramaEpisodeRequest{Text: "乙"})
		requireLimit(err)
		outline, err := svc.repo.DramaChapterOutline(id)
		if err != nil || len(outline) != 10 {
			t.Fatalf("rejected append changed the project: %v", err)
		}
		more := text + "乙"
		_, err = svc.UpdateDramaChapter("usr-drama", id, outline[9].ID, UpdateDramaChapterRequest{Text: &more})
		requireLimit(err)
		_, err = svc.CreateProjectUnit("usr-drama", id, CreateProjectUnitRequest{Title: "追加", SourceText: "乙"})
		requireLimit(err)
		_, err = svc.ImportProjectUnits("usr-drama", id, ImportProjectUnitsRequest{Units: []CreateProjectUnitRequest{{Title: "追加", SourceText: "乙"}}})
		requireLimit(err)
		_, err = svc.UpdateProjectUnit("usr-drama", id, outline[9].ID, UpdateProjectUnitRequest{SourceText: more})
		requireLimit(err)
		if _, err = svc.UpdateDramaChapter("usr-drama", id, outline[9].ID, UpdateDramaChapterRequest{Text: &text}); err != nil {
			t.Fatal(err)
		}
	}
	if len(fake.requests) != 0 {
		t.Fatal("import triggered generation")
	}
}

func TestDramaLocalSourceWindow(t *testing.T) {
	choice := DramaModelChoice{ChannelID: studioChannelID, ModelKey: "ahab-qwen38"}
	for _, limit := range []int{dramaPlanBatchRunes, dramaBibleSampleRunes} {
		if dramaSourceWindow(choice, limit) != 12000 || dramaSourceWindow(DramaModelChoice{ModelKey: "other"}, limit) != limit {
			t.Fatal("the smaller source window is specific to the local Qwen workflow")
		}
	}
}

func TestDramaAutoPlanUsesOriginalChapterNumbers(t *testing.T) {
	svc, fake := newDramaTestService(t)
	settings := DramaSettings{Models: fakeDramaModels, EpisodeMode: DramaEpisodeModeAuto, MediaMode: DramaMediaManual}
	chapters := []DramaChapterInput{{Title: "预留", Text: "甲"}, {Title: "二", Text: "乙"}, {Title: "三", Text: "丙"}, {Title: "四", Text: "丁"}}
	summary, err := svc.CreateDrama("usr-drama", CreateDramaRequest{Name: "分集顺序", Start: true, Settings: settings, Chapters: chapters, SelectedChapters: []int{1, 2, 3}})
	if err != nil {
		t.Fatal(err)
	}
	project := summary.Project.ID
	runDramaTicks(t, svc, project, 12)
	episodes, err := svc.repo.DramaEpisodes(project)
	if err != nil || len(episodes) != 3 || fake.byKind["plan"] != 1 {
		t.Fatalf("planned episodes: %+v, %v", episodes, err)
	}
	outline, err := svc.repo.DramaChapterOutline(project)
	if err != nil {
		t.Fatal(err)
	}
	for index, episode := range episodes {
		if !slices.Equal(decodeStringList(episode.ChapterIDsJSON), []string{outline[index+1].ID}) {
			t.Fatalf("episode %d associated with wrong source: %+v", index+1, episode)
		}
	}
	if episodes[2].Synopsis != "丁" {
		t.Fatalf("fallback synopsis lost its source: %+v", episodes[2])
	}
}

// 导入长篇时只选部分章节：未选中的章节原文保存为预留章节，不进入资产提取与分集；之后可在制作台加入。
func TestDramaSelectedChaptersReserveTheRest(t *testing.T) {
	svc, fake := newDramaTestService(t)
	settings := DramaSettings{ReviewMode: DramaReviewAuto, MediaMode: DramaMediaManual, Concurrency: 16, Models: fakeDramaModels, EpisodeMode: DramaEpisodeModeChapter, ChaptersPerEpisode: 2}
	chapters := []DramaChapterInput{{Title: "第一章", Text: "甲甲"}, {Title: "第二章", Text: "乙乙"}, {Title: "第三章", Text: "预留丙"}, {Title: "第四章", Text: "丁丁"}, {Title: "第五章", Text: "预留戊"}}
	summary, err := svc.CreateDrama("usr-drama", CreateDramaRequest{Name: "选章", Start: true, Settings: settings, Chapters: chapters, SelectedChapters: []int{0, 1, 3}})
	if err != nil {
		t.Fatal(err)
	}
	project := summary.Project.ID
	// 第一、二章相邻合成一集；第四章与第二章之间隔着预留章节，单独成集。
	if len(summary.Episodes) != 2 || summary.Production.ChapterCount != 3 || summary.Production.ReservedChapterCount != 2 || summary.Production.PlanCursor != 3 {
		t.Fatalf("selected chapters must produce 2 episodes and reserve 2 chapters: %+v %+v", summary.Episodes, summary.Production)
	}
	second, err := svc.repo.DramaEpisode(project, summary.Episodes[1].ID)
	if err != nil || len(decodeStringList(second.ChapterIDsJSON)) != 1 {
		t.Fatalf("chapters across a gap must not share an episode: %+v %v", second, err)
	}
	runDramaTicks(t, svc, project, 2)
	bible := ""
	for _, req := range fake.requests {
		if strings.Contains(req.Prompt, "小说原文抽样") {
			bible = req.Prompt
		}
	}
	if bible == "" || !strings.Contains(bible, "丁丁") || strings.Contains(bible, "预留") {
		t.Fatalf("asset extraction must only read selected chapters: %q", bible)
	}

	outline, err := svc.DramaChapterOutline("usr-drama", project)
	if err != nil || len(outline) != 5 {
		t.Fatalf("outline must list every chapter: %+v %v", outline, err)
	}
	if outline[0].Reserved || outline[0].EpisodeNumber != 1 || outline[3].EpisodeNumber != 2 || !outline[2].Reserved || !outline[4].Reserved || outline[2].EpisodeNumber != 0 {
		t.Fatalf("outline flags: %+v", outline)
	}
	if _, err := svc.DramaChapterOutline("someone", project); err == nil {
		t.Fatal("outline must check ownership")
	}
	if _, err := svc.ProduceDramaChapters("usr-drama", project, ProduceDramaChaptersRequest{ChapterIDs: []string{outline[0].ID}}); err == nil {
		t.Fatal("chapters already in production cannot be added again")
	}
	if _, err := svc.ProduceDramaChapters("someone", project, ProduceDramaChaptersRequest{ChapterIDs: []string{outline[2].ID}}); err == nil {
		t.Fatal("produce must check ownership")
	}

	result, err := svc.ProduceDramaChapters("usr-drama", project, ProduceDramaChaptersRequest{ChapterIDs: []string{outline[4].ID, outline[2].ID}})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.EpisodeIDs) != 2 {
		t.Fatalf("non-adjacent reserved chapters become separate episodes: %+v", result)
	}
	after, err := svc.DramaSummary("usr-drama", project)
	if err != nil {
		t.Fatal(err)
	}
	if after.Production.ReservedChapterCount != 0 || after.Production.ChapterCount != 5 || after.Production.PlanCursor != 5 || !after.Production.PlanDone || len(after.Episodes) != 4 {
		t.Fatalf("produced chapters must join the plan: %+v", after.Production)
	}
	third, err := svc.repo.DramaEpisode(project, result.EpisodeIDs[0])
	if err != nil || third.Number != 3 || third.Stage != model.DramaEpisodeQueued || decodeStringList(third.ChapterIDsJSON)[0] != outline[2].ID {
		t.Fatalf("new episodes follow chapter order after existing ones: %+v %v", third, err)
	}
}

func TestDramaSelectedChaptersValidation(t *testing.T) {
	svc, _ := newDramaTestService(t)
	settings := DramaSettings{ReviewMode: DramaReviewAuto, MediaMode: DramaMediaManual, Models: fakeDramaModels, EpisodeMode: DramaEpisodeModeChapter, ChaptersPerEpisode: 1}
	chapters := []DramaChapterInput{{Title: "第一章", Text: "甲"}, {Title: "第二章", Text: strings.Repeat("长", 13000)}}
	if _, err := svc.CreateDrama("usr-drama", CreateDramaRequest{Name: "越界", Settings: settings, Chapters: chapters, SelectedChapters: []int{2}}); err == nil {
		t.Fatal("out-of-range selection must be rejected")
	}
	// 拆分出的片段沿用原章的预留状态，之后可一起加入制作。
	summary, err := svc.CreateDrama("usr-drama", CreateDramaRequest{Name: "预留超长", Settings: settings, Chapters: chapters, SelectedChapters: []int{0}})
	if err != nil {
		t.Fatal(err)
	}
	outline, err := svc.DramaChapterOutline("usr-drama", summary.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(outline) != 3 || !outline[1].Reserved || !outline[2].Reserved || summary.Production.ReservedWordCount != 13000 {
		t.Fatalf("unexpected reserved chapters: %+v", outline)
	}
	if _, err := svc.ProduceDramaChapters("usr-drama", summary.Project.ID, ProduceDramaChaptersRequest{ChapterIDs: []string{outline[1].ID, outline[2].ID}}); err != nil {
		t.Fatal(err)
	}
}

func TestDramaLongSingleSource(t *testing.T) {
	svc, fake := newDramaTestService(t)
	for _, format := range []string{"script", "novel"} {
		original := strings.Repeat("𠮷甲", 50000)
		req := CreateDramaRequest{Name: format, SourceFormat: format, Chapters: []DramaChapterInput{{Title: "归家", Text: original}},
			Settings: DramaSettings{Models: fakeDramaModels, EpisodeMode: DramaEpisodeModeChapter, ChaptersPerEpisode: 1, MediaMode: DramaMediaManual}}
		result, err := svc.CreateDrama("usr-drama", req)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Episodes) < 2 || result.Production.WordCount != 100000 {
			t.Fatalf("lost source or skipped split: %+v", result.Production)
		}
		req.Chapters[0].Text += "一"
		if _, err = svc.CreateDrama("usr-drama", req); err == nil || !strings.Contains(err.Error(), "10 万字") {
			t.Fatalf("invalid limit error: %v", err)
		}
	}
	if len(fake.requests) != 0 {
		t.Fatal("import triggered generation")
	}
}
