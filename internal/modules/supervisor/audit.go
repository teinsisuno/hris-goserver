package supervisor

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"

	"gorm.io/gorm"

	"hris/internal/auth"
)

type auditEntry struct {
	Request     *http.Request
	WorkBaseID  int64
	PayPeriodID *int64
	Actor       *auth.User
	Action      string
	Table       string
	RecordID    int64
	RecordUUID  string
	BatchID     string
	Source      string
	OldValues   map[string]any
	NewValues   map[string]any
	IP          string
	UserAgent   string
}

type auditRow struct {
	UUID              string
	WorkBaseID        int64
	PayPeriodID       *int64
	BatchID           *string
	ActorUserID       *int64
	ActorName         string
	ActorDisplay      string
	ActorIsSuperadmin bool
	Action            string
	TableName         string
	RecordID          *int64
	RecordUUID        *string
	Source            string
	OldValues         string
	NewValues         string
	IP                string
	UserAgent         string
}

func maskActor(u *auth.User) string {
	if u == nil {
		return "System"
	}
	if u.IsSuperadmin {
		return "hrbranch"
	}
	return u.Name
}

func buildAuditRow(e auditEntry) (auditRow, error) {
	row := auditRow{
		UUID:        newUUID(),
		WorkBaseID:  e.WorkBaseID,
		PayPeriodID: e.PayPeriodID,
		Action:      e.Action,
		TableName:   e.Table,
		Source:      e.Source,
		IP:          e.IP,
		UserAgent:   e.UserAgent,
	}
	if row.Source == "" {
		row.Source = "manual"
	}
	if e.Actor != nil {
		id := e.Actor.ID
		row.ActorUserID = &id
		row.ActorName = e.Actor.Name
		row.ActorIsSuperadmin = e.Actor.IsSuperadmin
	} else {
		row.ActorName = "System"
	}
	row.ActorDisplay = maskActor(e.Actor)
	if e.RecordID > 0 {
		id := e.RecordID
		row.RecordID = &id
	}
	if e.RecordUUID != "" {
		u := e.RecordUUID
		row.RecordUUID = &u
	}
	if e.BatchID != "" {
		b := e.BatchID
		row.BatchID = &b
	}
	oldJSON, err := marshalMap(e.OldValues)
	if err != nil {
		return auditRow{}, err
	}
	newJSON, err := marshalMap(e.NewValues)
	if err != nil {
		return auditRow{}, err
	}
	row.OldValues = oldJSON
	row.NewValues = newJSON
	return row, nil
}

func marshalMap(m map[string]any) (string, error) {
	if len(m) == 0 {
		return "", nil
	}
	b, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// writeAudit menulis satu baris audit ke spv_audit_logs. Bila tx nil, dipakai DB handler.
func (h *handler) writeAudit(tx *gorm.DB, e auditEntry) error {
	if tx == nil {
		tx = h.deps.DB
	}
	row, err := buildAuditRow(e)
	if err != nil {
		return err
	}
	return tx.Exec(`INSERT INTO spv_audit_logs
		(uuid, work_base_id, pay_period_id, batch_id, actor_user_id, actor_name,
		 actor_display, actor_is_superadmin, action, table_name, record_id, record_uuid,
		 source, old_values, new_values, ip_address, user_agent, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NOW())`,
		row.UUID, row.WorkBaseID, nullableInt64Ptr(row.PayPeriodID), nullableStringPtr(row.BatchID),
		nullableInt64Ptr(row.ActorUserID), row.ActorName, row.ActorDisplay, row.ActorIsSuperadmin,
		row.Action, row.TableName, nullableInt64Ptr(row.RecordID), nullableStringPtr(row.RecordUUID),
		row.Source, nullableString(row.OldValues), nullableString(row.NewValues),
		nullableString(row.IP), nullableString(row.UserAgent),
	).Error
}

func diffMap(oldRow, newRow map[string]any) (map[string]any, map[string]any) {
	oldOut := map[string]any{}
	newOut := map[string]any{}
	for k, oldVal := range oldRow {
		newVal, exists := newRow[k]
		if !exists || !reflect.DeepEqual(oldVal, newVal) {
			oldOut[k] = oldVal
			if exists {
				newOut[k] = newVal
			}
		}
	}
	for k, newVal := range newRow {
		if _, exists := oldRow[k]; !exists {
			oldOut[k] = nil
			newOut[k] = newVal
		}
	}
	return oldOut, newOut
}

func nullableInt64Ptr(v *int64) any {
	if v == nil {
		return nil
	}
	return *v
}

func nullableStringPtr(v *string) any {
	if v == nil {
		return nil
	}
	return *v
}

func nullableString(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func newUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
