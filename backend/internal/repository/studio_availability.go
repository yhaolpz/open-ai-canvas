package repository

import (
	"gorm.io/gorm/clause"
	"time"
	"yingce/backend/internal/model"
)

// Local Comfy jobs bypass the HTTP provider logger. Record one completed result
// per successful route attempt, never one per /history poll or task acceptance.
// This projection deliberately avoids LogAPICall's billing and polling side effects.
func (r *Repository) RecordWorkflowSuccesses(channelID, attemptID string, since time.Time) error {
	if channelID == "" {
		return nil
	}
	type sample struct {
		ID, TaskID, UserID, ChannelID, ModelKey, Capability, Operation, ProviderRequestID string
		StartedAt, CompletedAt                                                            time.Time
	}
	var rows []sample
	q := r.db.Table("route_attempts AS a").Select("a.id, a.task_id, a.channel_id, a.started_at, a.completed_at, a.provider_request_id, t.user_id, t.operation, cm.model_key, cm.capability").
		Joins("JOIN channel_models cm ON cm.id=a.channel_model_id AND cm.channel_id=a.channel_id").
		Joins("JOIN tasks t ON t.id=a.task_id").
		Where("a.channel_id=? AND a.status=? AND a.completed_at IS NOT NULL AND t.user_id <> '' AND a.provider_request_id <> ''", channelID, "succeeded").
		Where("NOT EXISTS (SELECT 1 FROM api_call_logs l WHERE l.task_id=a.task_id AND l.channel_id=a.channel_id AND l.request_kind='create' AND l.status=? AND l.provider_request_id=a.provider_request_id)", model.ApiCallStatusSucceeded)
	if attemptID != "" {
		q = q.Where("a.id=?", attemptID)
	} else {
		q = q.Where("a.completed_at>=?", since)
	}
	if err := q.Find(&rows).Error; err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	logs := make([]model.ApiCallLog, 0, len(rows))
	for _, a := range rows {
		logs = append(logs, model.ApiCallLog{ID: a.ID, UserID: a.UserID, TaskID: a.TaskID, ChannelID: a.ChannelID, Model: a.ModelKey, Capability: a.Capability, Operation: a.Operation, ProviderRequestID: a.ProviderRequestID, Source: "backend-task", RequestKind: "create", APIFormat: "internal", Method: "INTERNAL", Path: "/task/provider-state", Status: model.ApiCallStatusSucceeded, StartedAt: a.StartedAt, CreatedAt: a.CompletedAt, DurationMs: max(0, a.CompletedAt.Sub(a.StartedAt).Milliseconds())})
	}
	return r.db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, DoNothing: true}).CreateInBatches(&logs, 16).Error
}
