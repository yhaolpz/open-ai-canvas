package app

import (
	"testing"
	"time"
	"yingce/backend/internal/model"
)

func TestStudioCompletedAvailability(t *testing.T) {
	s, db := newChannelModelTestService(t)
	if err := db.AutoMigrate(&model.RouteAttempt{}, &model.ApiCallLog{}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second).Add(time.Minute)
	for _, row := range []any{&model.ChannelModel{ID: "c", ModelKey: "ahab-qwen38", ChannelID: studioChannelID, Capability: "text"}, &model.Task{ID: "t", UserID: "u", Model: "ahab-comfy::ahab-qwen38"}, &model.ApiCallLog{ID: "error", ChannelID: studioChannelID, UserID: "u", Model: "ahab-qwen38", RequestKind: "create", Status: model.ApiCallStatusFailed, CreatedAt: now.Add(-time.Hour)}} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	for i, id := range []string{"old", "live", "progress", "failed"} {
		start := now.Add(-time.Duration(12-i) * time.Minute)
		end := start.Add(23 * time.Second)
		a := &model.RouteAttempt{ID: id, TaskID: "t", ChannelID: studioChannelID, ChannelModelID: "c", AttemptNumber: i + 1, ProviderRequestID: id, StartedAt: start}
		switch id {
		case "old":
			a.Status = "succeeded"
			a.CompletedAt = &end
		case "failed":
			a.Status = "failed"
			a.CompletedAt = &end
		default:
			a.Status = "running"
		}
		if err := db.Create(a).Error; err != nil {
			t.Fatal(err)
		}
		if id == "live" {
			s.finishTaskRouteAttempt(a, &model.Task{ProviderRequestID: id}, nil)
		}
	}
	var n int64
	db.Model(&model.ApiCallLog{}).Count(&n)
	if n != 2 {
		t.Fatalf("live write: %d", n)
	}
	for i := 0; i < 2; i++ {
		if err := s.repo.RecordWorkflowSuccesses(studioChannelID, "", now.Add(-24*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	result, err := s.publicModelAvailability([]PublicChannelCatalog{{ID: studioChannelID, Models: []PublicChannelModel{{ModelKey: "ahab-qwen38"}}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	a := result[publicModelAvailabilityKey{studioChannelID, "ahab-qwen38"}]
	if a == nil || a.SampleCount != 3 || len(a.RecentResults) != 3 || a.RecentResults[0] || !a.RecentResults[1] || !a.RecentResults[2] {
		t.Fatalf("%+v", a)
	}
}
