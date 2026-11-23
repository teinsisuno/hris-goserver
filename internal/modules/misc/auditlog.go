package misc

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"

	"hris/internal/httpx"
)

type auditLogRow struct {
	ID         int64          `gorm:"column:id"`
	UUID       sql.NullString `gorm:"column:uuid"`
	Context    string         `gorm:"column:context"`
	UserID     sql.NullInt64  `gorm:"column:user_id"`
	Action     string         `gorm:"column:action"`
	Module     sql.NullString `gorm:"column:module"`
	ModelType  string         `gorm:"column:model_type"`
	ModelID    int64          `gorm:"column:model_id"`
	OldValues  sql.NullString `gorm:"column:old_values"`
	NewValues  sql.NullString `gorm:"column:new_values"`
	IPAddress  sql.NullString `gorm:"column:ip_address"`
	UserAgent  sql.NullString `gorm:"column:user_agent"`
	DurationMS sql.NullInt64  `gorm:"column:duration_ms"`
	CreatedAt  sql.NullTime   `gorm:"column:created_at"`
	UpdatedAt  sql.NullTime   `gorm:"column:updated_at"`
}

func (h *handler) auditLogs(w http.ResponseWriter, r *http.Request) {
	page, perPage := httpx.PageParams(r, 15)
	offset := (page - 1) * perPage

	where := []string{"1=1"}
	args := []any{}
	q := r.URL.Query()
	if q.Has("context") {
		where = append(where, "`context` = ?")
		args = append(args, q.Get("context"))
	}
	if q.Has("user_id") {
		where = append(where, "user_id = ?")
		args = append(args, q.Get("user_id"))
	}
	if q.Has("action") {
		where = append(where, "action = ?")
		args = append(args, q.Get("action"))
	}
	clause := strings.Join(where, " AND ")

	var total int64
	_ = h.deps.DB.Table("audit_logs").Where(clause, args...).Count(&total).Error

	rows := []auditLogRow{}
	err := h.deps.DB.Table("audit_logs").Where(clause, args...).
		Order("created_at DESC").Order("id DESC").
		Offset(offset).Limit(perPage).Find(&rows).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat audit log.")
		return
	}

	userIDs := make([]int64, 0, len(rows))
	for _, row := range rows {
		if row.UserID.Valid {
			userIDs = append(userIDs, row.UserID.Int64)
		}
	}
	users := map[int64]httpx.H{}
	if len(userIDs) > 0 {
		var userRows []struct {
			ID    int64  `gorm:"column:id"`
			Name  string `gorm:"column:name"`
			Email string `gorm:"column:email"`
		}
		_ = h.deps.DB.Table("users").Select("id, name, email").
			Where("id IN ? AND deleted_at IS NULL", userIDs).Find(&userRows).Error
		for _, u := range userRows {
			users[u.ID] = httpx.H{"id": u.ID, "name": u.Name, "email": u.Email}
		}
	}

	out := make([]httpx.H, 0, len(rows))
	for _, row := range rows {
		var user any
		if row.UserID.Valid {
			if u, ok := users[row.UserID.Int64]; ok {
				user = u
			}
		}
		item := httpx.H{
			"id":          row.ID,
			"uuid":        nullStr(row.UUID),
			"context":     row.Context,
			"user_id":     nullInt(row.UserID),
			"action":      row.Action,
			"module":      nullStr(row.Module),
			"model_type":  row.ModelType,
			"model_id":    row.ModelID,
			"old_values":  decodeJSONCol(row.OldValues),
			"new_values":  decodeJSONCol(row.NewValues),
			"ip_address":  nullStr(row.IPAddress),
			"user_agent":  nullStr(row.UserAgent),
			"duration_ms": nullInt(row.DurationMS),
			"created_at":  nullTime(row.CreatedAt),
			"updated_at":  nullTime(row.UpdatedAt),
			"user":        user,
		}
		out = append(out, item)
	}

	httpx.JSON(w, http.StatusOK, paginator(r, out, total, page, perPage))
}

func decodeJSONCol(v sql.NullString) any {
	if !v.Valid || strings.TrimSpace(v.String) == "" {
		return nil
	}
	var decoded any
	if err := json.Unmarshal([]byte(v.String), &decoded); err != nil {
		return v.String
	}
	return decoded
}
