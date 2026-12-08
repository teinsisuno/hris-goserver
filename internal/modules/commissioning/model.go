package commissioning

import "time"

type Session struct {
	ID              int64      `gorm:"column:id" json:"id"`
	UUID            string     `gorm:"column:uuid" json:"uuid"`
	TemplateID      int64      `gorm:"column:template_id" json:"template_id"`
	TemplateCode    string     `gorm:"column:template_code" json:"template_code"`
	TemplateVersion int        `gorm:"column:template_version" json:"template_version"`
	Title           string     `gorm:"column:title" json:"title"`
	AppVersion      string     `gorm:"column:app_version" json:"app_version"`
	CompanyName     string     `gorm:"column:company_name" json:"company_name"`
	BranchName      string     `gorm:"column:branch_name" json:"branch_name"`
	Status          string     `gorm:"column:status" json:"status"`
	Notes           string     `gorm:"column:notes" json:"notes"`
	LockVersion     int        `gorm:"column:lock_version" json:"lock_version"`
	SnapshotHash    string     `gorm:"column:snapshot_hash" json:"snapshot_hash"`
	StartedAt       time.Time  `gorm:"column:started_at" json:"started_at"`
	ReadyAt         *time.Time `gorm:"column:ready_at" json:"ready_at"`
	CompletedAt     *time.Time `gorm:"column:completed_at" json:"completed_at"`
	CancelledAt     *time.Time `gorm:"column:cancelled_at" json:"cancelled_at"`
	ReopenCount     int        `gorm:"column:reopen_count" json:"reopen_count"`
	LastReopenedBy  *int64     `gorm:"column:last_reopened_by" json:"last_reopened_by"`
	LastReopenedAt  *time.Time `gorm:"column:last_reopened_at" json:"last_reopened_at"`
	ReopenReason    string     `gorm:"column:reopen_reason" json:"reopen_reason"`
	CreatedBy       int64      `gorm:"column:created_by" json:"created_by"`
	CreatedAt       time.Time  `gorm:"column:created_at" json:"created_at"`
	UpdatedAt       time.Time  `gorm:"column:updated_at" json:"updated_at"`
}

type SessionSection struct {
	ID        int64  `gorm:"column:id"`
	SessionID int64  `gorm:"column:session_id"`
	No        int    `gorm:"column:no"`
	Title     string `gorm:"column:title"`
	SortOrder int    `gorm:"column:sort_order"`
}

type SessionItem struct {
	ID             int64      `gorm:"column:id" json:"id"`
	SessionID      int64      `gorm:"column:session_id" json:"session_id"`
	SectionID      int64      `gorm:"column:section_id" json:"section_id"`
	TemplateItemID int64      `gorm:"column:template_item_id" json:"template_item_id"`
	PageNo         string     `gorm:"column:page_no" json:"page_no"`
	PageTitle      string     `gorm:"column:page_title" json:"page_title"`
	ProcessText    string     `gorm:"column:process_text" json:"process_text"`
	IsBackfill     bool       `gorm:"column:is_backfill" json:"is_backfill"`
	SortOrder      int        `gorm:"column:sort_order" json:"sort_order"`
	DevStatus      string     `gorm:"column:dev_status" json:"dev_status"`
	DevNote        string     `gorm:"column:dev_note" json:"dev_note"`
	DevCheckedBy   *int64     `gorm:"column:dev_checked_by" json:"dev_checked_by"`
	DevCheckedAt   *time.Time `gorm:"column:dev_checked_at" json:"dev_checked_at"`
	HRStatus       string     `gorm:"column:hr_status" json:"hr_status"`
	HRNote         string     `gorm:"column:hr_note" json:"hr_note"`
	HRCheckedBy    *int64     `gorm:"column:hr_checked_by" json:"hr_checked_by"`
	HRCheckedAt    *time.Time `gorm:"column:hr_checked_at" json:"hr_checked_at"`
	Priority       string     `gorm:"column:priority" json:"priority"`
	Pic            string     `gorm:"column:pic" json:"pic"`
	TargetDate     *time.Time `gorm:"column:target_date" json:"target_date"`
	LockVersion    int        `gorm:"column:lock_version" json:"lock_version"`
}

type Finding struct {
	ID            int64      `gorm:"column:id" json:"id"`
	UUID          string     `gorm:"column:uuid" json:"uuid"`
	SessionID     int64      `gorm:"column:session_id" json:"session_id"`
	SessionItemID int64      `gorm:"column:session_item_id" json:"session_item_id"`
	Code          string     `gorm:"column:code" json:"code"`
	Priority      string     `gorm:"column:priority" json:"priority"`
	Symptom       string     `gorm:"column:symptom" json:"symptom"`
	Expectation   string     `gorm:"column:expectation" json:"expectation"`
	Pic           string     `gorm:"column:pic" json:"pic"`
	TargetDate    *time.Time `gorm:"column:target_date" json:"target_date"`
	Status        string     `gorm:"column:status" json:"status"`
	CreatedBy     *int64     `gorm:"column:created_by" json:"created_by"`
	CreatedAt     time.Time  `gorm:"column:created_at" json:"created_at"`
	FixedBy       *int64     `gorm:"column:fixed_by" json:"fixed_by"`
	FixedAt       *time.Time `gorm:"column:fixed_at" json:"fixed_at"`
	VerifiedBy    *int64     `gorm:"column:verified_by" json:"verified_by"`
	VerifiedAt    *time.Time `gorm:"column:verified_at" json:"verified_at"`
	Notes         string     `gorm:"column:notes" json:"notes"`
	UpdatedAt     time.Time  `gorm:"column:updated_at" json:"updated_at"`
}

type Signature struct {
	ID           int64      `gorm:"column:id" json:"id"`
	UUID         string     `gorm:"column:uuid" json:"uuid"`
	SessionID    int64      `gorm:"column:session_id" json:"session_id"`
	Party        string     `gorm:"column:party" json:"party"`
	SignerUserID int64      `gorm:"column:signer_user_id" json:"signer_user_id"`
	SignerName   string     `gorm:"column:signer_name" json:"signer_name"`
	SignerRole   string     `gorm:"column:signer_role" json:"signer_role"`
	Method       string     `gorm:"column:method" json:"method"`
	Image        []byte     `gorm:"column:image_blob" json:"-"`
	ImageMime    string     `gorm:"column:image_mime" json:"-"`
	ImageSHA256  string     `gorm:"column:image_sha256" json:"image_sha256"`
	SnapshotHash string     `gorm:"column:snapshot_hash" json:"snapshot_hash"`
	SignedAt     time.Time  `gorm:"column:signed_at" json:"signed_at"`
	IPAddress    string     `gorm:"column:ip_address" json:"ip_address"`
	UserAgent    string     `gorm:"column:user_agent" json:"user_agent"`
	RevokedAt    *time.Time `gorm:"column:revoked_at" json:"revoked_at"`
	RevokedBy    *int64     `gorm:"column:revoked_by" json:"revoked_by"`
	RevokeReason string     `gorm:"column:revoke_reason" json:"revoke_reason"`
}
