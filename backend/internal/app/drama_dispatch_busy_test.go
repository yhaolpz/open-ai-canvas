//go:build cgo

package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mattn/go-sqlite3"
	"yingce/backend/internal/model"
)

func TestDramaPromptDispatchSQLiteBusy(t *testing.T) {
	for _, tc := range []struct {
		name  string
		err   sqlite3.Error
		retry bool
	}{
		{"busy snapshot", sqlite3.Error{Code: sqlite3.ErrBusy, ExtendedCode: sqlite3.ErrBusySnapshot}, true},
		{"locked", sqlite3.Error{Code: sqlite3.ErrLocked}, true},
		{"constraint", sqlite3.Error{Code: sqlite3.ErrConstraint}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, fake := newDramaTestService(t)
			project := createTestDrama(t, svc, DramaReviewAuto).Project.ID
			var jobID, segmentID string
			calls := 0
			svc.dramaTaskHook = func(user string, req CreateTaskRequest, timeline *renderProject) (*model.Task, error) {
				meta, _ := req.Input["metadata"].(map[string]any)
				if meta["dramaJobKind"] == model.DramaJobSegmentPrompt {
					if jobID == "" {
						jobID, segmentID = stringValue(meta["dramaJobId"]), stringValue(meta["shotId"])
					}
					if meta["shotId"] == segmentID {
						calls++
						if calls == 1 {
							return nil, fmt.Errorf("insert task: %w", tc.err)
						}
					}
				}
				return fake.submit(user, req, timeline)
			}
			load := func() (*model.DramaJob, *model.DramaSegment) {
				t.Helper()
				job, err := svc.repo.DramaJob(project, jobID)
				if err != nil {
					t.Fatal(err)
				}
				segment, err := svc.repo.DramaSegment(project, segmentID)
				if err != nil {
					t.Fatal(err)
				}
				return job, segment
			}
			for tick := 0; tick < 20 && calls == 0; tick++ {
				runDramaTicks(t, svc, project, 1)
			}
			if calls != 1 {
				t.Fatalf("first dispatch calls = %d", calls)
			}
			job, segment := load()
			if tc.retry {
				if job.Status != model.DramaJobQueued || job.TaskID != "" || job.Attempt != 0 || strings.Contains(job.AttemptsJSON, "rejected") {
					t.Fatalf("busy dispatch: job=%s task=%q attempt=%d history=%s", job.Status, job.TaskID, job.Attempt, job.AttemptsJSON)
				}
				if segment.PromptStatus == model.DramaMediaFailed || segment.PromptError != "" {
					t.Fatalf("busy prompt: %s %q", segment.PromptStatus, segment.PromptError)
				}
				runDramaTicks(t, svc, project, 1)
				if calls != 2 {
					t.Fatalf("next tick calls = %d", calls)
				}
			}
			runDramaTicks(t, svc, project, 20)
			job, segment = load()
			if tc.retry {
				if calls != 2 || job.Status != model.DramaJobSucceeded || job.TaskID == "" || segment.PromptStatus != model.DramaMediaReady {
					t.Fatalf("recovery: calls=%d job=%s task=%q prompt=%s", calls, job.Status, job.TaskID, segment.PromptStatus)
				}
			} else if calls != 1 || job.Status != model.DramaJobFailed || segment.PromptStatus != model.DramaMediaFailed || !strings.Contains(segment.PromptError, tc.err.Error()) {
				t.Fatalf("rejection: calls=%d job=%s prompt=%s %q", calls, job.Status, segment.PromptStatus, segment.PromptError)
			}
		})
	}
}
