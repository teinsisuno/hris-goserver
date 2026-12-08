package commissioning

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"hris/internal/auth"
	"hris/internal/httpx"
)

type createFindingBody struct {
	Priority    string `json:"priority"`
	Symptom     string `json:"symptom"`
	Expectation string `json:"expectation"`
	Pic         string `json:"pic"`
	TargetDate  string `json:"target_date"`
}

type updateFindingBody struct {
	Status      string  `json:"status"`
	Priority    *string `json:"priority"`
	Symptom     *string `json:"symptom"`
	Expectation *string `json:"expectation"`
	Pic         *string `json:"pic"`
	TargetDate  *string `json:"target_date"`
	Notes       *string `json:"notes"`
}

func canCreateFinding(user *auth.User) bool {
	if user == nil {
		return false
	}
	if user.IsSuperadmin {
		return true
	}
	return user.CanScope("commissioning_dev", auth.ScopeUpdate) ||
		user.CanScope("commissioning_hr", auth.ScopeUpdate) ||
		user.CanScope("commissioning", auth.ScopeUpdate)
}

func findingEditable(status string) bool {
	return status != "verified"
}

func canTransitionFinding(user *auth.User, finding Finding, next string) bool {
	if user == nil {
		return false
	}
	if finding.Status == "verified" {
		return false
	}
	if user.IsSuperadmin {
		return true
	}
	switch next {
	case "fixed":
		return finding.Status == "open" && user.CanScope("commissioning_dev", auth.ScopeUpdate)
	case "verified":
		if finding.Status != "fixed" {
			return false
		}
		if finding.FixedBy != nil && *finding.FixedBy == user.ID {
			return false
		}
		return user.CanScope("commissioning_hr", auth.ScopeUpdate)
	case "open":
		return finding.Status == "fixed" && user.CanScope("commissioning_hr", auth.ScopeUpdate)
	case "cancelled":
		if finding.CreatedBy != nil && *finding.CreatedBy == user.ID {
			return true
		}
		return user.CanScope("commissioning", auth.ScopeUpdate)
	default:
		return false
	}
}

func validateCancelNote(notes string) error {
	if strings.TrimSpace(notes) == "" {
		return fmt.Errorf("pembatalan temuan wajib memiliki catatan alasan")
	}
	return nil
}

func parseDate(value string) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return nil, fmt.Errorf("tanggal harus berformat YYYY-MM-DD")
	}
	return &parsed, nil
}

func (h *handler) createFinding(w http.ResponseWriter, r *http.Request) {
	sessionID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	itemID, ok := pathID(w, r, "itemId")
	if !ok {
		return
	}
	if !canCreateFinding(auth.UserFrom(r.Context())) {
		httpx.Err(w, http.StatusForbidden, "Anda tidak boleh menambah temuan.")
		return
	}
	var body createFindingBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.Validation(w, map[string][]string{"body": {"Body tidak valid."}})
		return
	}
	target, err := parseDate(body.TargetDate)
	if err != nil {
		httpx.Validation(w, map[string][]string{"target_date": {err.Error()}})
		return
	}
	finding, err := h.createFindingRecord(sessionID, itemID, body.Priority, body.Symptom, body.Expectation, body.Pic, target, currentUserID(r))
	if err != nil {
		h.findingError(w, err)
		return
	}
	h.writeAudit(r, "finding.create", "commissioning_finding", finding.ID, nil, finding)
	detail, _ := h.loadSessionDetail(sessionID)
	httpx.JSON(w, http.StatusCreated, httpx.H{"data": finding, "progress": detail.Progress})
}

func (h *handler) updateFinding(w http.ResponseWriter, r *http.Request) {
	sessionID, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	findingID, ok := pathID(w, r, "findingId")
	if !ok {
		return
	}
	current, err := h.loadFinding(sessionID, findingID)
	if err != nil {
		h.findingError(w, err)
		return
	}
	if !findingEditable(current.Status) {
		httpx.Validation(w, map[string][]string{"status": {"Temuan yang sudah verified bersifat final; buat temuan baru untuk koreksi."}})
		return
	}
	var body updateFindingBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.Validation(w, map[string][]string{"body": {"Body tidak valid."}})
		return
	}
	nextStatus := current.Status
	if body.Status != "" {
		nextStatus = body.Status
	}
	if nextStatus == "cancelled" {
		notes := current.Notes
		if body.Notes != nil {
			notes = *body.Notes
		}
		if err := validateCancelNote(notes); err != nil {
			httpx.Validation(w, map[string][]string{"notes": {err.Error()}})
			return
		}
	}
	if nextStatus != current.Status && !canTransitionFinding(auth.UserFrom(r.Context()), current, nextStatus) {
		httpx.Err(w, http.StatusForbidden, "Anda tidak boleh melakukan perubahan status ini.")
		return
	}
	updates := map[string]any{"updated_at": time.Now()}
	if body.Status != "" {
		updates["status"] = body.Status
		switch body.Status {
		case "fixed":
			updates["fixed_by"] = currentUserID(r)
			updates["fixed_at"] = time.Now()
		case "verified":
			updates["verified_by"] = currentUserID(r)
			updates["verified_at"] = time.Now()
		case "open":
			updates["fixed_by"] = nil
			updates["fixed_at"] = nil
			updates["verified_by"] = nil
			updates["verified_at"] = nil
		}
	}
	if body.Priority != nil {
		updates["priority"] = *body.Priority
	}
	if body.Symptom != nil {
		updates["symptom"] = *body.Symptom
	}
	if body.Expectation != nil {
		updates["expectation"] = *body.Expectation
	}
	if body.Pic != nil {
		updates["pic"] = *body.Pic
	}
	if body.TargetDate != nil {
		target, err := parseDate(*body.TargetDate)
		if err != nil {
			httpx.Validation(w, map[string][]string{"target_date": {err.Error()}})
			return
		}
		updates["target_date"] = target
	}
	if body.Notes != nil {
		updates["notes"] = *body.Notes
	}
	if err := h.updateFindingRecord(sessionID, findingID, updates, currentUserID(r)); err != nil {
		h.findingError(w, err)
		return
	}
	updated, _ := h.loadFinding(sessionID, findingID)
	h.writeAudit(r, "finding.update", "commissioning_finding", findingID, current, updated)
	detail, _ := h.loadSessionDetail(sessionID)
	httpx.JSON(w, http.StatusOK, httpx.H{"data": updated, "progress": detail.Progress})
}

func (h *handler) findingError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.Err(w, http.StatusNotFound, "Temuan atau item tidak ditemukan.")
	case errors.Is(err, ErrLocked):
		httpx.Err(w, http.StatusConflict, "Sesi sudah dikunci.")
	case errors.Is(err, ErrConflict):
		httpx.Err(w, http.StatusConflict, "Data sudah berubah. Muat ulang lalu coba lagi.")
	default:
		httpx.Validation(w, map[string][]string{"finding": {err.Error()}})
	}
}

func (h *handler) loadFinding(sessionID, findingID int64) (Finding, error) {
	var finding Finding
	err := h.deps.DB.Table("commissioning_findings").
		Where("id = ? AND session_id = ?", findingID, sessionID).Take(&finding).Error
	if err != nil {
		return Finding{}, ErrNotFound
	}
	return finding, nil
}

func (h *handler) createFindingRecord(sessionID, itemID int64, priority, symptom, expectation, pic string, targetDate *time.Time, userID int64) (Finding, error) {
	session, err := h.loadSession(sessionID)
	if err != nil {
		return Finding{}, err
	}
	if session.Status == StatusPartiallySigned || session.Status == StatusCompleted || session.Status == StatusCancelled {
		return Finding{}, ErrLocked
	}
	var itemCount int64
	if err := h.deps.DB.Table("commissioning_session_items").
		Where("id = ? AND session_id = ?", itemID, sessionID).Count(&itemCount).Error; err != nil {
		return Finding{}, err
	}
	if itemCount == 0 {
		return Finding{}, ErrNotFound
	}
	if priority == "" {
		priority = "P2"
	}
	switch priority {
	case "P0", "P1", "P2":
	default:
		return Finding{}, fmt.Errorf("prioritas harus P0, P1, atau P2")
	}
	if symptom == "" {
		return Finding{}, fmt.Errorf("gejala wajib diisi")
	}
	var next int64
	if err := h.deps.DB.Raw(`SELECT COALESCE(MAX(CAST(SUBSTRING(code, 3) AS UNSIGNED)), 0) + 1
		FROM commissioning_findings WHERE session_id = ?`, sessionID).Scan(&next).Error; err != nil {
		return Finding{}, err
	}
	now := time.Now()
	finding := Finding{
		UUID:          newUUID(),
		SessionID:     sessionID,
		SessionItemID: itemID,
		Code:          fmt.Sprintf("K-%03d", next),
		Priority:      priority,
		Symptom:       symptom,
		Expectation:   expectation,
		Pic:           pic,
		TargetDate:    targetDate,
		Status:        "open",
		CreatedBy:     &userID,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := h.deps.DB.Table("commissioning_findings").Create(&finding).Error; err != nil {
		return Finding{}, err
	}
	h.refreshItemSummaries(sessionID)
	h.refreshSessionGate(sessionID)
	return finding, nil
}

func (h *handler) updateFindingRecord(sessionID, findingID int64, updates map[string]any, userID int64) error {
	session, err := h.loadSession(sessionID)
	if err != nil {
		return err
	}
	if session.Status == StatusPartiallySigned || session.Status == StatusCompleted || session.Status == StatusCancelled {
		return ErrLocked
	}
	result := h.deps.DB.Table("commissioning_findings").
		Where("id = ? AND session_id = ?", findingID, sessionID).Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	h.refreshItemSummaries(sessionID)
	h.refreshSessionGate(sessionID)
	return nil
}

func (h *handler) refreshItemSummaries(sessionID int64) {
	var findings []Finding
	if err := h.deps.DB.Table("commissioning_findings").
		Where("session_id = ? AND status NOT IN ('verified','cancelled')", sessionID).
		Order("priority").Find(&findings).Error; err != nil {
		return
	}
	type summary struct {
		priority string
		pic      string
		target   *time.Time
	}
	byItem := map[int64]summary{}
	rank := map[string]int{"P0": 0, "P1": 1, "P2": 2}
	for _, finding := range findings {
		current, ok := byItem[finding.SessionItemID]
		if !ok || rank[finding.Priority] < rank[current.priority] {
			byItem[finding.SessionItemID] = summary{
				priority: finding.Priority,
				pic:      finding.Pic,
				target:   finding.TargetDate,
			}
		}
	}
	var itemIDs []int64
	if err := h.deps.DB.Table("commissioning_session_items").
		Where("session_id = ?", sessionID).Pluck("id", &itemIDs).Error; err != nil {
		return
	}
	for _, itemID := range itemIDs {
		if value, ok := byItem[itemID]; ok {
			h.deps.DB.Exec(`UPDATE commissioning_session_items
				SET priority = ?, pic = ?, target_date = ? WHERE id = ?`,
				value.priority, value.pic, value.target, itemID)
			continue
		}
		h.deps.DB.Exec(`UPDATE commissioning_session_items
			SET priority = NULL, pic = NULL, target_date = NULL WHERE id = ?`, itemID)
	}
}
