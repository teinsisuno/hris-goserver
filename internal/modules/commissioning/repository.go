package commissioning

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

var (
	ErrNotFound = errors.New("commissioning: not found")
	ErrConflict = errors.New("commissioning: conflict")
	ErrLocked   = errors.New("commissioning: session locked")
)

type SessionDetail struct {
	Session    Session         `json:"session"`
	Sections   []SectionView   `json:"sections"`
	Findings   []Finding       `json:"findings"`
	Signatures []SignatureView `json:"signatures"`
	Progress   Gate            `json:"progress"`
}

type SectionView struct {
	No    int        `json:"no"`
	Title string     `json:"title"`
	Pages []PageView `json:"pages"`
}

type PageView struct {
	No    string        `json:"no"`
	Title string        `json:"title"`
	Items []SessionItem `json:"items"`
}

type SignatureView struct {
	Party        string     `json:"party"`
	SignerName   string     `json:"signer_name"`
	SignerRole   string     `json:"signer_role"`
	Method       string     `json:"method"`
	Image        []byte     `json:"-"`
	ImageSHA256  string     `json:"image_sha256"`
	SnapshotHash string     `json:"snapshot_hash"`
	SignedAt     time.Time  `json:"signed_at"`
	RevokedAt    *time.Time `json:"revoked_at"`
}

func (h *handler) loadSession(id int64) (Session, error) {
	var session Session
	err := h.deps.DB.Table("commissioning_sessions").Where("id = ?", id).Take(&session).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Session{}, ErrNotFound
	}
	return session, err
}

func (h *handler) loadSessionDetail(id int64) (SessionDetail, error) {
	session, err := h.loadSession(id)
	if err != nil {
		return SessionDetail{}, err
	}

	var sections []SessionSection
	if err := h.deps.DB.Table("commissioning_session_sections").
		Where("session_id = ?", id).Order("sort_order").Find(&sections).Error; err != nil {
		return SessionDetail{}, err
	}
	var items []SessionItem
	if err := h.deps.DB.Table("commissioning_session_items").
		Where("session_id = ?", id).Order("sort_order").Find(&items).Error; err != nil {
		return SessionDetail{}, err
	}
	var findings []Finding
	if err := h.deps.DB.Table("commissioning_findings").
		Where("session_id = ?", id).Order("code").Find(&findings).Error; err != nil {
		return SessionDetail{}, err
	}
	var signatures []Signature
	if err := h.deps.DB.Table("commissioning_signatures").
		Select("id, uuid, session_id, party, signer_user_id, signer_name, signer_role, method, image_mime, image_sha256, snapshot_hash, signed_at, ip_address, user_agent, revoked_at, revoked_by, revoke_reason").
		Where("session_id = ? AND revoked_at IS NULL", id).
		Order("signed_at").Find(&signatures).Error; err != nil {
		return SessionDetail{}, err
	}

	detail := SessionDetail{
		Session:  session,
		Findings: findings,
		Progress: EvaluateGate(items, findings),
	}
	for _, signature := range signatures {
		detail.Signatures = append(detail.Signatures, SignatureView{
			Party:        signature.Party,
			SignerName:   signature.SignerName,
			SignerRole:   signature.SignerRole,
			Method:       signature.Method,
			ImageSHA256:  signature.ImageSHA256,
			SnapshotHash: signature.SnapshotHash,
			SignedAt:     signature.SignedAt,
			RevokedAt:    signature.RevokedAt,
		})
	}

	for _, section := range sections {
		sectionView := SectionView{No: section.No, Title: section.Title}
		pageIndex := map[string]int{}
		for _, item := range items {
			if item.SectionID != section.ID {
				continue
			}
			key := item.PageNo + "\x00" + item.PageTitle
			idx, ok := pageIndex[key]
			if !ok {
				idx = len(sectionView.Pages)
				pageIndex[key] = idx
				sectionView.Pages = append(sectionView.Pages, PageView{No: item.PageNo, Title: item.PageTitle})
			}
			sectionView.Pages[idx].Items = append(sectionView.Pages[idx].Items, item)
		}
		detail.Sections = append(detail.Sections, sectionView)
	}
	return detail, nil
}

func (h *handler) createSessionRecord(templateID int64, tpl Template, title, appVersion, notes string, userID int64) (Session, error) {
	var template templateRow
	if err := h.deps.DB.Table("commissioning_templates").
		Where("id = ? AND is_active = 1", templateID).Take(&template).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Session{}, ErrNotFound
		}
		return Session{}, err
	}
	var sections []templateSectionRow
	if err := h.deps.DB.Table("commissioning_template_sections").
		Where("template_id = ?", templateID).Order("sort_order").Find(&sections).Error; err != nil {
		return Session{}, err
	}
	var templateItems []templateItemRow
	if err := h.deps.DB.Table("commissioning_template_items").
		Where("template_id = ?", templateID).Order("sort_order").Find(&templateItems).Error; err != nil {
		return Session{}, err
	}
	if len(sections) == 0 || len(templateItems) == 0 {
		return Session{}, ErrNotFound
	}
	if title == "" {
		title = "Commissioning " + template.Title
	}

	var companyName string
	_ = h.deps.DB.Table("companies").Select("name").Where("deleted_at IS NULL").Order("id").Limit(1).Scan(&companyName).Error
	var branchName string
	_ = h.deps.DB.Table("branches").Select("name").Where("deleted_at IS NULL").Order("id").Limit(1).Scan(&branchName).Error

	tx := h.deps.DB.Begin()
	if tx.Error != nil {
		return Session{}, tx.Error
	}
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			panic(r)
		}
	}()

	now := time.Now()
	session := Session{
		UUID:            newUUID(),
		TemplateID:      template.ID,
		TemplateCode:    template.Code,
		TemplateVersion: template.Version,
		Title:           title,
		AppVersion:      appVersion,
		CompanyName:     companyName,
		BranchName:      branchName,
		Status:          StatusInProgress,
		Notes:           notes,
		LockVersion:     1,
		StartedAt:       now,
		CreatedBy:       userID,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := tx.Table("commissioning_sessions").Create(&session).Error; err != nil {
		tx.Rollback()
		return Session{}, err
	}

	sectionIDs := map[int64]int64{}
	for _, section := range sections {
		row := SessionSection{
			SessionID: session.ID,
			No:        section.No,
			Title:     section.Title,
			SortOrder: section.SortOrder,
		}
		if err := tx.Table("commissioning_session_sections").Create(&row).Error; err != nil {
			tx.Rollback()
			return Session{}, err
		}
		sectionIDs[section.ID] = row.ID
	}

	for _, item := range templateItems {
		row := SessionItem{
			SessionID:      session.ID,
			SectionID:      sectionIDs[item.SectionID],
			TemplateItemID: item.ID,
			PageNo:         item.PageNo,
			PageTitle:      item.PageTitle,
			ProcessText:    item.ProcessText,
			IsBackfill:     item.IsBackfill,
			SortOrder:      item.SortOrder,
			DevStatus:      ItemPending,
			HRStatus:       ItemPending,
			LockVersion:    1,
		}
		if err := tx.Table("commissioning_session_items").Create(&row).Error; err != nil {
			tx.Rollback()
			return Session{}, err
		}
	}

	if err := tx.Commit().Error; err != nil {
		return Session{}, err
	}
	return session, nil
}

func (h *handler) updateSessionRecord(id int64, title, appVersion, notes string, lockVersion int) (Session, error) {
	session, err := h.loadSession(id)
	if err != nil {
		return Session{}, err
	}
	if session.Status == StatusPartiallySigned || session.Status == StatusCompleted || session.Status == StatusCancelled {
		return Session{}, ErrLocked
	}
	result := h.deps.DB.Exec(`UPDATE commissioning_sessions
		SET title = ?, app_version = ?, notes = ?, updated_at = NOW(), lock_version = lock_version + 1
		WHERE id = ? AND lock_version = ?`,
		title, appVersion, notes, id, lockVersion)
	if result.Error != nil {
		return Session{}, result.Error
	}
	if result.RowsAffected == 0 {
		return Session{}, ErrConflict
	}
	return h.loadSession(id)
}
