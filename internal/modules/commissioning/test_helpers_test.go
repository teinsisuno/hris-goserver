package commissioning

import (
	"testing"
	"time"

	"gorm.io/gorm"
)

func seedOneItemSession(t *testing.T, gdb *gorm.DB) (Session, SessionItem) {
	t.Helper()
	now := time.Now()
	session := Session{
		UUID:            newUUID(),
		TemplateID:      0,
		TemplateCode:    "test",
		TemplateVersion: 1,
		Title:           "Sesi Uji",
		Status:          StatusInProgress,
		LockVersion:     1,
		StartedAt:       now,
		CreatedBy:       7,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := gdb.Table("commissioning_sessions").Create(&session).Error; err != nil {
		t.Fatalf("seed session: %v", err)
	}
	section := SessionSection{
		SessionID: session.ID,
		No:        1,
		Title:     "Dashboard",
		SortOrder: 1,
	}
	if err := gdb.Table("commissioning_session_sections").Create(&section).Error; err != nil {
		t.Fatalf("seed section: %v", err)
	}
	item := SessionItem{
		SessionID:      session.ID,
		SectionID:      section.ID,
		TemplateItemID: 1,
		PageNo:         "1.1",
		PageTitle:      "Login",
		ProcessText:    "Login",
		SortOrder:      1,
		DevStatus:      ItemPending,
		HRStatus:       ItemPending,
		LockVersion:    1,
	}
	if err := gdb.Table("commissioning_session_items").Create(&item).Error; err != nil {
		t.Fatalf("seed item: %v", err)
	}
	return session, item
}

func cleanupSession(t *testing.T, gdb *gorm.DB, sessionID int64) {
	t.Helper()
	for _, table := range []string{
		"commissioning_findings",
		"commissioning_signatures",
		"commissioning_session_items",
		"commissioning_session_sections",
	} {
		if err := gdb.Exec("DELETE FROM "+table+" WHERE session_id = ?", sessionID).Error; err != nil {
			t.Logf("cleanup %s: %v", table, err)
		}
	}
	if err := gdb.Exec("DELETE FROM commissioning_sessions WHERE id = ?", sessionID).Error; err != nil {
		t.Logf("cleanup sessions: %v", err)
	}
}
