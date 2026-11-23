package leave

import (
	"crypto/rand"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// ── Tipe kolom khusus ────────────────────────────────────────────────────

// Date is a DATE column serialized as YYYY-MM-DD (Laravel date:Y-m-d cast).
type Date struct{ time.Time }

func (d *Date) Scan(v any) error {
	t, ok := scanTime(v)
	if !ok {
		d.Time = time.Time{}
		return nil
	}
	d.Time = t
	return nil
}

func (d Date) MarshalJSON() ([]byte, error) {
	if d.Time.IsZero() {
		return []byte("null"), nil
	}
	return json.Marshal(d.Time.Format("2006-01-02"))
}

func (d Date) Value() (driver.Value, error) {
	if d.Time.IsZero() {
		return nil, nil
	}
	return d.Time.Format("2006-01-02"), nil
}

func (d Date) Str() string {
	if d.Time.IsZero() {
		return ""
	}
	return d.Time.Format("2006-01-02")
}

// NDate is a nullable DATE column.
type NDate struct {
	time.Time
	Valid bool
}

func (d *NDate) Scan(v any) error {
	t, ok := scanTime(v)
	d.Valid = ok
	if ok {
		d.Time = t
	} else {
		d.Time = time.Time{}
	}
	return nil
}

func (d NDate) MarshalJSON() ([]byte, error) {
	if !d.Valid || d.Time.IsZero() {
		return []byte("null"), nil
	}
	return json.Marshal(d.Time.Format("2006-01-02"))
}

func (d NDate) Value() (driver.Value, error) {
	if !d.Valid || d.Time.IsZero() {
		return nil, nil
	}
	return d.Time.Format("2006-01-02"), nil
}

func (d NDate) Str() string {
	if !d.Valid || d.Time.IsZero() {
		return ""
	}
	return d.Time.Format("2006-01-02")
}

// NTime is a nullable timestamp serialized in Laravel's ISO8601 shape.
type NTime struct {
	time.Time
	Valid bool
}

func (t *NTime) Scan(v any) error {
	tm, ok := scanTime(v)
	t.Valid = ok
	if ok {
		t.Time = tm
	} else {
		t.Time = time.Time{}
	}
	return nil
}

func (t NTime) MarshalJSON() ([]byte, error) {
	if !t.Valid || t.Time.IsZero() {
		return []byte("null"), nil
	}
	return json.Marshal(t.Time.UTC().Format("2006-01-02T15:04:05.000000Z"))
}

func (t NTime) Value() (driver.Value, error) {
	if !t.Valid || t.Time.IsZero() {
		return nil, nil
	}
	return t.Time, nil
}

// JSONField preserves raw JSON (Laravel array cast). Empty/absent becomes null.
type JSONField []byte

func (j *JSONField) Scan(v any) error {
	switch val := v.(type) {
	case nil:
		*j = nil
	case []byte:
		*j = append((*j)[:0], val...)
	case string:
		*j = []byte(val)
	default:
		b, _ := json.Marshal(val)
		*j = b
	}
	return nil
}

func (j JSONField) Value() (driver.Value, error) {
	if len(j) == 0 || string(j) == "null" {
		return nil, nil
	}
	return string(j), nil
}

func (j JSONField) MarshalJSON() ([]byte, error) {
	if len(j) == 0 || string(j) == "null" {
		return []byte("null"), nil
	}
	return j, nil
}

func scanTime(v any) (time.Time, bool) {
	switch val := v.(type) {
	case nil:
		return time.Time{}, false
	case time.Time:
		return val, true
	case []byte:
		return parseAnyTime(string(val))
	case string:
		return parseAnyTime(val)
	}
	return time.Time{}, false
}

func parseAnyTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	layouts := []string{
		"2006-01-02 15:04:05.999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05.999999Z07:00",
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02",
	}
	for _, l := range layouts {
		if t, err := time.ParseInLocation(l, s, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// ── Model cuti ───────────────────────────────────────────────────────────

type LeaveType struct {
	ID                   int64        `gorm:"column:id" json:"id"`
	UUID                 *string      `gorm:"column:uuid" json:"uuid"`
	Code                 string       `gorm:"column:code" json:"code"`
	Name                 string       `gorm:"column:name" json:"name"`
	Category             string       `gorm:"column:category" json:"category"`
	BalanceType          string       `gorm:"column:balance_type" json:"balance_type"`
	IsPaid               bool         `gorm:"column:is_paid" json:"is_paid"`
	AffectsDailyWorker   bool         `gorm:"column:affects_daily_worker" json:"affects_daily_worker"`
	AffectsMonthlyWorker bool         `gorm:"column:affects_monthly_worker" json:"affects_monthly_worker"`
	RequiresAttachment   bool         `gorm:"column:requires_attachment" json:"requires_attachment"`
	AttachmentHint       *string      `gorm:"column:attachment_hint" json:"attachment_hint"`
	DayCountBasis        string       `gorm:"column:day_count_basis" json:"day_count_basis"`
	ColorHex             *string      `gorm:"column:color_hex" json:"color_hex"`
	IsActive             bool         `gorm:"column:is_active" json:"is_active"`
	SortOrder            int          `gorm:"column:sort_order" json:"sort_order"`
	MaxDays              *float64     `gorm:"column:max_days" json:"max_days"`
	MaxConsecutiveDays   *float64     `gorm:"column:max_consecutive_days" json:"max_consecutive_days"`
	MinNoticeDays        int          `gorm:"column:min_notice_days" json:"min_notice_days"`
	MinServiceMonths     int          `gorm:"column:min_service_months" json:"min_service_months"`
	ApplicableGender     string       `gorm:"column:applicable_gender" json:"applicable_gender"`
	AllowHalfDay         bool         `gorm:"column:allow_half_day" json:"allow_half_day"`
	CreatedAt            NTime        `gorm:"column:created_at" json:"created_at"`
	UpdatedAt            NTime        `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt            NTime        `gorm:"column:deleted_at" json:"deleted_at"`
	CreatedBy            *int64       `gorm:"column:created_by" json:"created_by"`
	UpdatedBy            *int64       `gorm:"column:updated_by" json:"updated_by"`
	Policy               *LeavePolicy `gorm:"-" json:"policy"`
}

func (t *LeaveType) consumesBalance() bool   { return t.BalanceType == "decrement" }
func (t *LeaveType) countsWorkingDays() bool { return t.DayCountBasis == "working" }
func (t *LeaveType) isLeaveCategory() bool {
	return t.Category == "leave" || t.Category == "sick" || t.Category == "special"
}
func (t *LeaveType) isPermitCategory() bool { return t.Category == "permit" }

type LeavePolicy struct {
	ID                       int64      `gorm:"column:id" json:"id"`
	UUID                     string     `gorm:"column:uuid" json:"uuid"`
	ScopeType                string     `gorm:"column:scope_type" json:"scope_type"`
	ScopeID                  *int64     `gorm:"column:scope_id" json:"scope_id"`
	EffectiveDate            NDate      `gorm:"column:effective_date" json:"effective_date"`
	EndDate                  NDate      `gorm:"column:end_date" json:"end_date"`
	Version                  int        `gorm:"column:version" json:"version"`
	LeaveTypeID              int64      `gorm:"column:leave_type_id" json:"leave_type_id"`
	Name                     string     `gorm:"column:name" json:"name"`
	Description              *string    `gorm:"column:description" json:"description"`
	MaxCarryForwardDays      *int64     `gorm:"column:max_carry_forward_days" json:"max_carry_forward_days"`
	CarryForwardExpiryMonths *int64     `gorm:"column:carry_forward_expiry_months" json:"carry_forward_expiry_months"`
	EncashmentEnabled        bool       `gorm:"column:encashment_enabled" json:"encashment_enabled"`
	EncashmentMaxDays        *int64     `gorm:"column:encashment_max_days" json:"encashment_max_days"`
	AllowNegativeBalance     bool       `gorm:"column:allow_negative_balance" json:"allow_negative_balance"`
	IsActive                 bool       `gorm:"column:is_active" json:"is_active"`
	SortOrder                int        `gorm:"column:sort_order" json:"sort_order"`
	EntitlementDays          float64    `gorm:"column:entitlement_days" json:"entitlement_days"`
	AccrualMethod            string     `gorm:"column:accrual_method" json:"accrual_method"`
	AccrualDaysPerMonth      *float64   `gorm:"column:accrual_days_per_month" json:"accrual_days_per_month"`
	MinServiceMonths         int        `gorm:"column:min_service_months" json:"min_service_months"`
	CarryForwardMode         string     `gorm:"column:carry_forward_mode" json:"carry_forward_mode"`
	CreatedAt                NTime      `gorm:"column:created_at" json:"created_at"`
	UpdatedAt                NTime      `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt                NTime      `gorm:"column:deleted_at" json:"deleted_at"`
	CreatedBy                *int64     `gorm:"column:created_by" json:"created_by"`
	UpdatedBy                *int64     `gorm:"column:updated_by" json:"updated_by"`
	LeaveType                *LeaveType `gorm:"-" json:"leave_type"`
}

func (p *LeavePolicy) carriesForward() bool { return p.CarryForwardMode != "none" }

func (p *LeavePolicy) carryForwardAllowance(remaining float64) float64 {
	if !p.carriesForward() || remaining <= 0 {
		return 0
	}
	if p.CarryForwardMode == "limited" {
		max := float64(0)
		if p.MaxCarryForwardDays != nil {
			max = float64(*p.MaxCarryForwardDays)
		}
		return math.Min(remaining, max)
	}
	return remaining
}

type LeavePeriod struct {
	ID             int64   `gorm:"column:id" json:"id"`
	UUID           string  `gorm:"column:uuid" json:"uuid"`
	Name           string  `gorm:"column:name" json:"name"`
	StartDate      Date    `gorm:"column:start_date" json:"start_date"`
	EndDate        Date    `gorm:"column:end_date" json:"end_date"`
	IsCarryForward bool    `gorm:"column:is_carry_forward" json:"is_carry_forward"`
	Status         string  `gorm:"column:status" json:"status"`
	IsGenerated    bool    `gorm:"column:is_generated" json:"is_generated"`
	ClosedAt       NTime   `gorm:"column:closed_at" json:"closed_at"`
	ClosedBy       *int64  `gorm:"column:closed_by" json:"closed_by"`
	RecapNotes     *string `gorm:"column:recap_notes" json:"recap_notes"`
	CreatedAt      NTime   `gorm:"column:created_at" json:"created_at"`
	UpdatedAt      NTime   `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt      NTime   `gorm:"column:deleted_at" json:"deleted_at"`
	CreatedBy      *int64  `gorm:"column:created_by" json:"created_by"`
	UpdatedBy      *int64  `gorm:"column:updated_by" json:"updated_by"`
}

func (p *LeavePeriod) isClosed() bool { return p.Status == "closed" }
func (p *LeavePeriod) covers(date string) bool {
	return date >= p.StartDate.Str() && date <= p.EndDate.Str()
}

type LeaveRequest struct {
	ID               int64             `gorm:"column:id" json:"id"`
	UUID             string            `gorm:"column:uuid" json:"uuid"`
	EmployeeID       int64             `gorm:"column:employee_id" json:"employee_id"`
	LeaveTypeID      int64             `gorm:"column:leave_type_id" json:"leave_type_id"`
	LeavePeriodID    *int64            `gorm:"column:leave_period_id" json:"leave_period_id"`
	StartDate        Date              `gorm:"column:start_date" json:"start_date"`
	EndDate          Date              `gorm:"column:end_date" json:"end_date"`
	TanggalTransaksi NDate             `gorm:"column:tanggal_transaksi" json:"tanggal_transaksi"`
	DaysRequested    float64           `gorm:"column:days_requested" json:"days_requested"`
	DaysCalendar     float64           `gorm:"column:days_calendar" json:"days_calendar"`
	DaysWorking      float64           `gorm:"column:days_working" json:"days_working"`
	DayCountBasis    string            `gorm:"column:day_count_basis" json:"day_count_basis"`
	SisaCuti         *float64          `gorm:"column:sisa_cuti" json:"sisa_cuti"`
	Reason           *string           `gorm:"column:reason" json:"reason"`
	Note             JSONField         `gorm:"column:note" json:"note"`
	DocumentNumber   *string           `gorm:"column:document_number" json:"document_number"`
	Status           string            `gorm:"column:status" json:"status"`
	ApprovedBy       *int64            `gorm:"column:approved_by" json:"approved_by"`
	ApprovedAt       NTime             `gorm:"column:approved_at" json:"approved_at"`
	RejectionReason  *string           `gorm:"column:rejection_reason" json:"rejection_reason"`
	CancelledBy      *int64            `gorm:"column:cancelled_by" json:"cancelled_by"`
	CancelledAt      NTime             `gorm:"column:cancelled_at" json:"cancelled_at"`
	SubmittedAt      NTime             `gorm:"column:submitted_at" json:"submitted_at"`
	CreatedAt        NTime             `gorm:"column:created_at" json:"created_at"`
	UpdatedAt        NTime             `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt        NTime             `gorm:"column:deleted_at" json:"deleted_at"`
	CreatedBy        *int64            `gorm:"column:created_by" json:"created_by"`
	UpdatedBy        *int64            `gorm:"column:updated_by" json:"updated_by"`
	LeaveType        *LeaveType        `gorm:"-" json:"leave_type"`
	LeavePeriod      *LeavePeriod      `gorm:"-" json:"leave_period"`
	Documents        []LeaveDocument   `gorm:"-" json:"documents"`
	Employee         *Employee         `gorm:"-" json:"employee"`
	Days             []LeaveRequestDay `gorm:"-" json:"days"`
}

func (r *LeaveRequest) isPending() bool { return r.Status == "pending" }
func (r *LeaveRequest) periodID() int64 {
	if r.LeavePeriodID == nil {
		return 0
	}
	return *r.LeavePeriodID
}

type LeaveRequestDay struct {
	ID             int64   `gorm:"column:id" json:"id"`
	UUID           string  `gorm:"column:uuid" json:"uuid"`
	LeaveRequestID int64   `gorm:"column:leave_request_id" json:"leave_request_id"`
	EmployeeID     int64   `gorm:"column:employee_id" json:"employee_id"`
	Date           Date    `gorm:"column:date" json:"date"`
	Portion        float64 `gorm:"column:portion" json:"portion"`
	IsWorkingDay   bool    `gorm:"column:is_working_day" json:"is_working_day"`
	DaySource      *string `gorm:"column:day_source" json:"day_source"`
	Note           *string `gorm:"column:note" json:"note"`
	CreatedAt      NTime   `gorm:"column:created_at" json:"created_at"`
	UpdatedAt      NTime   `gorm:"column:updated_at" json:"updated_at"`
	CreatedBy      *int64  `gorm:"column:created_by" json:"created_by"`
	UpdatedBy      *int64  `gorm:"column:updated_by" json:"updated_by"`
}

func (d *LeaveRequestDay) charged() bool { return d.Portion > 0 }

type LeaveDocument struct {
	ID             int64   `gorm:"column:id" json:"id"`
	UUID           *string `gorm:"column:uuid" json:"uuid"`
	LeaveRequestID int64   `gorm:"column:leave_request_id" json:"leave_request_id"`
	Title          *string `gorm:"column:title" json:"title"`
	FilePath       string  `gorm:"column:file_path" json:"file_path"`
	FileName       *string `gorm:"column:file_name" json:"file_name"`
	FileSize       *string `gorm:"column:file_size" json:"file_size"`
	MimeType       *string `gorm:"column:mime_type" json:"mime_type"`
	Notes          *string `gorm:"column:notes" json:"notes"`
	CreatedAt      NTime   `gorm:"column:created_at" json:"created_at"`
	UpdatedAt      NTime   `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt      NTime   `gorm:"column:deleted_at" json:"deleted_at"`
	CreatedBy      *int64  `gorm:"column:created_by" json:"created_by"`
	UpdatedBy      *int64  `gorm:"column:updated_by" json:"updated_by"`
}

type LeaveChangeRequest struct {
	ID               int64         `gorm:"column:id" json:"id"`
	UUID             *string       `gorm:"column:uuid" json:"uuid"`
	LeaveRequestID   int64         `gorm:"column:leave_request_id" json:"leave_request_id"`
	NewStartDate     Date          `gorm:"column:new_start_date" json:"new_start_date"`
	NewEndDate       Date          `gorm:"column:new_end_date" json:"new_end_date"`
	NewDaysRequested float64       `gorm:"column:new_days_requested" json:"new_days_requested"`
	NewDaysCalendar  float64       `gorm:"column:new_days_calendar" json:"new_days_calendar"`
	NewDaysWorking   float64       `gorm:"column:new_days_working" json:"new_days_working"`
	Reason           *string       `gorm:"column:reason" json:"reason"`
	Status           string        `gorm:"column:status" json:"status"`
	RejectionReason  *string       `gorm:"column:rejection_reason" json:"rejection_reason"`
	ApprovedBy       *int64        `gorm:"column:approved_by" json:"approved_by"`
	ApprovedAt       NTime         `gorm:"column:approved_at" json:"approved_at"`
	CreatedBy        *int64        `gorm:"column:created_by" json:"created_by"`
	UpdatedBy        *int64        `gorm:"column:updated_by" json:"updated_by"`
	CreatedAt        NTime         `gorm:"column:created_at" json:"created_at"`
	UpdatedAt        NTime         `gorm:"column:updated_at" json:"updated_at"`
	LeaveRequest     *LeaveRequest `gorm:"-" json:"leave_request"`
}

type EmployeeLeave struct {
	ID              int64    `gorm:"column:id" json:"id"`
	UUID            string   `gorm:"column:uuid" json:"uuid"`
	EmployeeID      int64    `gorm:"column:employee_id" json:"employee_id"`
	LeaveTypeID     int64    `gorm:"column:leave_type_id" json:"leave_type_id"`
	LeavePeriodID   int64    `gorm:"column:leave_period_id" json:"leave_period_id"`
	ReferenceID     *int64   `gorm:"column:reference_id" json:"reference_id"`
	AmountAfter     *float64 `gorm:"column:amount_after" json:"amount_after"`
	EffectiveDate   NDate    `gorm:"column:effective_date" json:"effective_date"`
	ExpiresAt       NDate    `gorm:"column:expires_at" json:"expires_at"`
	TransactionType string   `gorm:"column:transaction_type" json:"transaction_type"`
	Amount          float64  `gorm:"column:amount" json:"amount"`
	IdempotencyKey  string   `gorm:"column:idempotency_key" json:"idempotency_key"`
	ReferenceType   *string  `gorm:"column:reference_type" json:"reference_type"`
	Description     *string  `gorm:"column:description" json:"description"`
	CreatedAt       NTime    `gorm:"column:created_at" json:"created_at"`
	UpdatedAt       NTime    `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt       NTime    `gorm:"column:deleted_at" json:"deleted_at"`
	CreatedBy       *int64   `gorm:"column:created_by" json:"created_by"`
	UpdatedBy       *int64   `gorm:"column:updated_by" json:"updated_by"`
	LeaveTypeName   *string  `gorm:"-" json:"leave_type_name"`
	LeavePeriodName *string  `gorm:"-" json:"leave_period_name"`
}

// Named is a tiny {id,name} relation.
type Named struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type Employee struct {
	ID           int64   `gorm:"column:id" json:"id"`
	NoUrut       *int    `gorm:"column:no_urut" json:"no_urut"`
	UUID         string  `gorm:"column:uuid" json:"uuid"`
	UserID       *int64  `gorm:"column:user_id" json:"user_id"`
	EmployeeCode string  `gorm:"column:employee_code" json:"employee_code"`
	Nip          *string `gorm:"column:nip" json:"nip"`
	Nik          *string `gorm:"column:nik" json:"nik"`
	Name         string  `gorm:"column:name" json:"name"`
	Photo        *string `gorm:"column:photo" json:"photo"`
	IsActive     bool    `gorm:"column:is_active" json:"is_active"`
	SyncedAt     NTime   `gorm:"column:synced_at" json:"synced_at"`
	CreatedBy    *int64  `gorm:"column:created_by" json:"created_by"`
	UpdatedBy    *int64  `gorm:"column:updated_by" json:"updated_by"`
	CreatedAt    NTime   `gorm:"column:created_at" json:"created_at"`
	UpdatedAt    NTime   `gorm:"column:updated_at" json:"updated_at"`
	DeletedAt    NTime   `gorm:"column:deleted_at" json:"deleted_at"`
	Department   *Named  `gorm:"-" json:"department,omitempty"`
	Position     *Named  `gorm:"-" json:"position,omitempty"`
	JoinDate     NDate   `gorm:"-" json:"join_date"`
}

// ── Utilitas ─────────────────────────────────────────────────────────────

func today() string { return time.Now().Format("2006-01-02") }

func round2(f float64) float64 { return math.Round(f*100) / 100 }

func uuid() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

const tokenAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

func randomString(n int) string {
	buf := make([]byte, n)
	_, _ = rand.Read(buf)
	out := make([]byte, n)
	for i, b := range buf {
		out[i] = tokenAlphabet[int(b)%len(tokenAlphabet)]
	}
	return string(out)
}

func randomHex(n int) string {
	b := make([]byte, (n+1)/2)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)[:n]
}

func dateRange(start, end string) []string {
	s, ok1 := parseDate(start)
	e, ok2 := parseDate(end)
	if !ok1 || !ok2 || s.After(e) {
		return []string{}
	}
	var out []string
	for d := s; !d.After(e); d = d.AddDate(0, 0, 1) {
		out = append(out, d.Format("2006-01-02"))
	}
	return out
}

func parseDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	for _, l := range []string{"2006-01-02", "2006-01-02 15:04:05", time.RFC3339} {
		if t, err := time.ParseInLocation(l, s, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func addMonths(t time.Time, n int) time.Time { return t.AddDate(0, n, 0) }

// wholeMonths is Calendar's diffInMonths (absolute, whole months only).
func wholeMonths(a, b time.Time) int {
	if a.After(b) {
		a, b = b, a
	}
	months := (b.Year()-a.Year())*12 + int(b.Month()) - int(a.Month())
	if b.Day() < a.Day() {
		months--
	}
	if months < 0 {
		months = 0
	}
	return months
}

func itoa(n int) string { return strconv.Itoa(n) }

func atoiOr(s string, fallback int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return fallback
	}
	return n
}

func boolOf(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return t == "1" || strings.EqualFold(t, "true") || strings.EqualFold(t, "on")
	case float64:
		return t != 0
	case int:
		return t != 0
	case json.Number:
		f, _ := t.Float64()
		return f != 0
	}
	return false
}

func floatOf(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case float32:
		return float64(t)
	case int:
		return float64(t)
	case int64:
		return float64(t)
	case json.Number:
		f, _ := t.Float64()
		return f
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f
	}
	return 0
}

func strOf(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case nil:
		return ""
	case float64:
		if t == math.Trunc(t) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case json.Number:
		return t.String()
	case bool:
		if t {
			return "1"
		}
		return "0"
	}
	return fmt.Sprint(v)
}

func nullableUserID(id int64) any {
	if id <= 0 {
		return nil
	}
	return id
}

func timePtr(t time.Time) NTime { return NTime{Time: t, Valid: true} }

func sqlNow() time.Time { return time.Now() }

var _ = sql.ErrNoRows
