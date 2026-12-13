//go:build cgo

package prompts

import (
	"strings"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

func TestUpgradeShortDramaOutlinePreservesCustomPrompts(t *testing.T) {
	const original = `你是短剧编剧。根据用户的一句话故事，生成一部短剧的标题、一句话简介和 {{章节数量}} 个章节。生成要求：叙事采用{{叙事结构}}结构，每章约 {{每章字数}} 字，使用{{叙事视角}}视角，整体基调{{整体基调}}，主要角色约 {{角色规模}}，章节篇幅{{章节篇幅}}。`
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	if err := db.AutoMigrate(&model.PromptTemplate{}, &model.UserPromptCustomization{}); err != nil {
		t.Fatal(err)
	}
	repo := repository.New(db)
	s := New(repo, nil)
	const op = OperationShortDramaOutline
	template := model.PromptTemplate{ID: "outline", Operation: op, Version: 1, Content: original, Enabled: true}
	if err := repo.SavePromptTemplate(&template); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{promptCustomizationAppend, promptCustomizationRewrite} {
		if err := repo.SaveUserPromptCustomization(&model.UserPromptCustomization{
			ID: mode, UserID: mode, Operation: op, Mode: mode, Content: "全片无声", BaseTemplateID: template.ID,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.EnsureDefaultPromptTemplates(); err != nil {
		t.Fatal(err)
	}
	for mode, wantDefault := range map[string]bool{promptCustomizationAppend: true, promptCustomizationRewrite: false} {
		prompt, err := s.CompilePrompt(mode, op, map[string]string{"用户故事": "老人与猫"})
		if err != nil {
			t.Fatal(err)
		}
		if prompt.TemplateID != template.ID || strings.Contains(prompt.Content, "对手戏") != wantDefault ||
			!strings.Contains(prompt.Content, "全片无声") || !strings.Contains(prompt.Content, "老人与猫") || !strings.Contains(prompt.Content, "short-drama-outline/v1") {
			t.Fatalf("unexpected %s prompt after default upgrade: %+v", mode, prompt)
		}
	}
	template.Content = original + "风格自定。"
	if err := repo.SavePromptTemplate(&template); err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureDefaultPromptTemplates(); err != nil {
		t.Fatal(err)
	}
	if got, err := repo.ActivePromptTemplate(op); err != nil || got.Content != template.Content {
		t.Fatalf("edited template changed: %+v, err=%v", got, err)
	}
}
