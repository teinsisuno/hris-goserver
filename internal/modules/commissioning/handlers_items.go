package commissioning

import (
	"encoding/json"
	"errors"
	"net/http"

	"hris/internal/auth"
	"hris/internal/httpx"
)

type updateItemBody struct {
	Status      string `json:"status"`
	Note        string `json:"note"`
	LockVersion int    `json:"lock_version"`
}

func canUpdateParty(user *auth.User, party string) bool {
	if user == nil {
		return false
	}
	if user.IsSuperadmin {
		return true
	}
	switch party {
	case "dev":
		return user.CanScope("commissioning_dev", auth.ScopeUpdate)
	case "hr":
		return user.CanScope("commissioning_hr", auth.ScopeUpdate)
	default:
		return false
	}
}

func (h *handler) updateDevItem(w http.ResponseWriter, r *http.Request) {
	h.updateItem(w, r, "dev")
}

func (h *handler) updateHRItem(w http.ResponseWriter, r *http.Request) {
	h.updateItem(w, r, "hr")
}

func (h *handler) updateItem(w http.ResponseWriter, r *http.Request, party string) {
	sessionID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	itemID, ok := pathID(w, r, "itemId")
	if !ok {
		return
	}
	if !canUpdateParty(auth.UserFrom(r.Context()), party) {
		httpx.Err(w, http.StatusForbidden, "Anda tidak boleh mengisi kolom ini.")
		return
	}
	var body updateItemBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.Validation(w, map[string][]string{"body": {"Body tidak valid."}})
		return
	}
	item, err := h.updateItemRecord(sessionID, itemID, party, body.Status, body.Note, body.LockVersion, currentUserID(r))
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			httpx.Err(w, http.StatusNotFound, "Item commissioning tidak ditemukan.")
		case errors.Is(err, ErrConflict):
			httpx.Err(w, http.StatusConflict, "Item sudah berubah. Muat ulang lalu coba lagi.")
		case errors.Is(err, ErrLocked):
			httpx.Err(w, http.StatusConflict, "Sesi sudah dikunci.")
		default:
			httpx.Validation(w, map[string][]string{"status": {err.Error()}})
		}
		return
	}
	detail, err := h.loadSessionDetail(sessionID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Item tersimpan tetapi gagal memuat sesi.")
		return
	}
	action := "item.dev_update"
	if party == "hr" {
		action = "item.hr_update"
	}
	h.writeAudit(r, action, "commissioning_session_item", item.ID, nil, item)
	httpx.JSON(w, http.StatusOK, httpx.H{"data": item, "progress": detail.Progress})
}

func (h *handler) updateItemRecord(sessionID, itemID int64, party, status, note string, lockVersion int, userID int64) (SessionItem, error) {
	if err := ValidateItemStatus(status, note); err != nil {
		return SessionItem{}, err
	}
	session, err := h.loadSession(sessionID)
	if err != nil {
		return SessionItem{}, err
	}
	if session.Status == StatusPartiallySigned || session.Status == StatusCompleted || session.Status == StatusCancelled {
		return SessionItem{}, ErrLocked
	}

	var result = h.deps.DB.Exec("SELECT 1")
	switch party {
	case "dev":
		result = h.deps.DB.Exec(`UPDATE commissioning_session_items
			SET dev_status = ?, dev_note = ?, dev_checked_by = ?, dev_checked_at = NOW(),
			    updated_at = NOW(), lock_version = lock_version + 1
			WHERE id = ? AND session_id = ? AND lock_version = ?`,
			status, note, userID, itemID, sessionID, lockVersion)
	case "hr":
		result = h.deps.DB.Exec(`UPDATE commissioning_session_items
			SET hr_status = ?, hr_note = ?, hr_checked_by = ?, hr_checked_at = NOW(),
			    updated_at = NOW(), lock_version = lock_version + 1
			WHERE id = ? AND session_id = ? AND lock_version = ?`,
			status, note, userID, itemID, sessionID, lockVersion)
	default:
		return SessionItem{}, errors.New("party tidak dikenal")
	}
	if result.Error != nil {
		return SessionItem{}, result.Error
	}
	if result.RowsAffected == 0 {
		return SessionItem{}, ErrConflict
	}

	var item SessionItem
	if err := h.deps.DB.Table("commissioning_session_items").Where("id = ?", itemID).Take(&item).Error; err != nil {
		return SessionItem{}, err
	}
	h.refreshSessionGate(sessionID)
	return item, nil
}

func (h *handler) refreshSessionGate(sessionID int64) {
	var items []SessionItem
	var findings []Finding
	if err := h.deps.DB.Table("commissioning_session_items").Where("session_id = ?", sessionID).Find(&items).Error; err != nil {
		return
	}
	if err := h.deps.DB.Table("commissioning_findings").Where("session_id = ?", sessionID).Find(&findings).Error; err != nil {
		return
	}
	gate := EvaluateGate(items, findings)
	var session Session
	if err := h.deps.DB.Table("commissioning_sessions").Where("id = ?", sessionID).Take(&session).Error; err != nil {
		return
	}
	if session.Status != StatusInProgress && session.Status != StatusReadyToSign {
		return
	}
	if gate.Ready && session.Status != StatusReadyToSign {
		h.deps.DB.Exec(`UPDATE commissioning_sessions SET status = ?, ready_at = NOW(), updated_at = NOW() WHERE id = ?`, StatusReadyToSign, sessionID)
	}
	if !gate.Ready && session.Status == StatusReadyToSign {
		h.deps.DB.Exec(`UPDATE commissioning_sessions SET status = ?, ready_at = NULL, updated_at = NOW() WHERE id = ?`, StatusInProgress, sessionID)
	}
}
