package skills

import "testing"

func TestStudioBuiltinUpgradeKeepsFreshMetadataOnFirstBoot(t *testing.T) {
	svc, db := newCatalogTest(t)
	if err := svc.EnsureBuiltinSkills(); err != nil {
		t.Fatal(err)
	}
	const id = "yingce-short-drama-workflow"
	initial, err := svc.repo.SkillAnyStatus(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Table("skills").Where("id = ?", id).Updates(map[string]any{
		"content_hash": "previous-hash", "name": "Old name", "description": "Old description", "author_name": "Old author",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := svc.EnsureBuiltinSkills(); err != nil {
		t.Fatal(err)
	}
	updated, err := svc.repo.SkillAnyStatus(id)
	if err != nil {
		t.Fatal(err)
	}
	if updated.CurrentVersionID == initial.CurrentVersionID || updated.ContentHash != initial.ContentHash || updated.Name != initial.Name || updated.AuthorName != initial.AuthorName || updated.Description != initial.Description {
		t.Fatalf("upgrade restored stale metadata: %q %q %q", updated.Name, updated.AuthorName, updated.Description)
	}
}
