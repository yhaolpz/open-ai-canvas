package app

import (
	"testing"

	"yingce/backend/internal/model"
)

func TestStudioLocalGenerationWithoutCredits(t *testing.T) {
	s, db := newChannelModelTestService(t)
	actor := &model.User{ID: "admin", Role: model.UserRoleAdmin}
	const key = "ahab-image-1"
	cat := &StudioCatalog{Endpoint: "http://127.0.0.1:8188", Entries: map[string][]string{"workflows": {studioFlows()[key].File}}}
	if err := s.syncStudioCatalog(actor, cat); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AHAB_COMFYUI_URL", cat.Endpoint)
	if !s.studioUnmetered(studioChannelID) || s.studioUnmetered("other") {
		t.Fatal("wrong channel for local studio")
	}
	row, err := s.repo.ChannelModelByKey(studioChannelID, key)
	if err != nil {
		t.Fatal(err)
	}
	for _, tier := range row.PriceTiers {
		if err := db.Model(&tier).Update("enabled", false).Error; err != nil {
			t.Fatal(err)
		}
	}
	catalog, err := s.ModelCatalogForUser(actor, nil)
	if err != nil || len(catalog.Channels) != 1 || len(catalog.Channels[0].Models) != 1 {
		t.Fatalf("missing studio catalog: %v", err)
	}
	item := catalog.Channels[0].Models[0]
	if !item.Available || item.PriceLabel != "" || item.DisplayPrice != nil || len(item.PriceTiers) != 0 {
		t.Fatalf("local model retained a price or was hidden: %+v", item)
	}
	input := map[string]any{"mode": "image", "config": map[string]any{"channelId": studioChannelID, "model": key}}
	order, err := s.taskBillingOrder(actor.ID, &model.Task{Type: "canvas_image"}, input)
	if order != nil || err != nil {
		t.Fatalf("local order: %v %v", order, err)
	}
	access, err := s.userGroupAccessForUser(actor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.resolveSystemChannelModelSelection(access, input, "canvas_image", ""); err != nil {
		t.Fatalf("no price should be required: %v", err)
	}
	t.Setenv("AHAB_COMFYUI_URL", "http://example.com:8188")
	if s.studioUnmetered(studioChannelID) {
		t.Fatal("external endpoint must not enable local studio")
	}
}

func TestStudioLocalDramaIgnoresLegacyBudget(t *testing.T) {
	s, fake := newDramaTestService(t)
	project := createTestDrama(t, s, DramaReviewAuto).Project.ID
	seedDramaBillingOrder(t, fake.db, project, "held", model.BillingOrder{AmountMicrocredits: 100, Status: model.BillingStatusReserved})
	if err := s.repo.UpdateDramaProduction(project, map[string]any{"budget_microcredits": 100}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AHAB_COMFYUI_URL", "http://127.0.0.1:8188")
	if err := s.ensureDramaCanvasBudget(project); err != nil {
		t.Fatal(err)
	}
	runDramaTicks(t, s, project, 1)
	if len(fake.requests) == 0 {
		t.Fatal("stale budget blocked local drama workflow")
	}
}
