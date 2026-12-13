//go:build cgo

package repository

import (
	"errors"
	"testing"

	"github.com/mattn/go-sqlite3"
	"yingce/backend/internal/model"
)

func TestLockDramaTaskAdmissionReservesSQLiteWriterBeforeReads(t *testing.T) {
	admission, other := agentLifecycleRepositories(t, "sqlite")
	// 两个连接共享同一 WAL 文件。竞争写入立即返回，避免依赖调度顺序或 sleep。
	pool, err := other.db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	if err := other.db.Exec("PRAGMA busy_timeout = 0").Error; err != nil {
		t.Fatal(err)
	}
	insert := func() error {
		return other.db.Create(&model.Task{ID: "other-task", UserID: "user"}).Error
	}
	var count int64
	err = admission.Transaction(func(repo *Repository) error {
		if err := repo.LockDramaTaskAdmission(); err != nil {
			return err
		}
		if err := other.db.Model(&model.Task{}).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("reader during admission: count=%d err=%v", count, err)
		}
		var busy sqlite3.Error
		if err := insert(); !errors.As(err, &busy) || busy.Code != sqlite3.ErrBusy {
			t.Fatalf("competing insert before first read: got %v, want SQLITE_BUSY", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := insert(); err != nil {
		t.Fatalf("insert after admission committed: %v", err)
	}
	if err := admission.db.Model(&model.Task{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("admission created extra tasks: count=%d err=%v", count, err)
	}
}
