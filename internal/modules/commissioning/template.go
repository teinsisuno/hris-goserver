package commissioning

import (
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"gorm.io/gorm"
)

//go:embed templates/core-v1.json
var embeddedTemplates embed.FS

type Template struct {
	Code      string            `json:"code"`
	Version   int               `json:"version"`
	Title     string            `json:"title"`
	SourceDoc string            `json:"source_doc"`
	Checksum  string            `json:"-"`
	Sections  []TemplateSection `json:"sections"`
	Items     []TemplateItem    `json:"items"`
}

type TemplateSection struct {
	No        int    `json:"no"`
	Title     string `json:"title"`
	SortOrder int    `json:"sort_order"`
}

type TemplateItem struct {
	SectionNo   int    `json:"section_no"`
	PageNo      string `json:"page_no"`
	PageTitle   string `json:"page_title"`
	ProcessText string `json:"process_text"`
	IsBackfill  bool   `json:"is_backfill"`
	SortOrder   int    `json:"sort_order"`
}

type SeedResult struct {
	TemplateID int64
	Sections   int
	Items      int
	Action     string
}

type templateRow struct {
	ID        int64     `gorm:"column:id;primaryKey"`
	UUID      string    `gorm:"column:uuid"`
	Code      string    `gorm:"column:code"`
	Version   int       `gorm:"column:version"`
	Title     string    `gorm:"column:title"`
	SourceDoc string    `gorm:"column:source_doc"`
	Checksum  string    `gorm:"column:checksum"`
	IsActive  int       `gorm:"column:is_active"`
	CreatedBy int64     `gorm:"column:created_by"`
	CreatedAt time.Time `gorm:"column:created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at"`
}

type templateSectionRow struct {
	ID         int64     `gorm:"column:id;primaryKey"`
	TemplateID int64     `gorm:"column:template_id"`
	No         int       `gorm:"column:no"`
	Title      string    `gorm:"column:title"`
	SortOrder  int       `gorm:"column:sort_order"`
	CreatedAt  time.Time `gorm:"column:created_at"`
	UpdatedAt  time.Time `gorm:"column:updated_at"`
}

type templateItemRow struct {
	ID          int64     `gorm:"column:id;primaryKey"`
	TemplateID  int64     `gorm:"column:template_id"`
	SectionID   int64     `gorm:"column:section_id"`
	PageNo      string    `gorm:"column:page_no"`
	PageTitle   string    `gorm:"column:page_title"`
	ProcessText string    `gorm:"column:process_text"`
	IsBackfill  bool      `gorm:"column:is_backfill"`
	SortOrder   int       `gorm:"column:sort_order"`
	CreatedAt   time.Time `gorm:"column:created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at"`
}

func LoadEmbeddedTemplate() (Template, error) {
	raw, err := embeddedTemplates.ReadFile("templates/core-v1.json")
	if err != nil {
		return Template{}, fmt.Errorf("baca template: %w", err)
	}
	var tpl Template
	if err := json.Unmarshal(raw, &tpl); err != nil {
		return Template{}, fmt.Errorf("decode template: %w", err)
	}
	sort.Slice(tpl.Sections, func(i, j int) bool {
		return tpl.Sections[i].SortOrder < tpl.Sections[j].SortOrder
	})
	sort.Slice(tpl.Items, func(i, j int) bool {
		return tpl.Items[i].SortOrder < tpl.Items[j].SortOrder
	})
	seen := map[int]bool{}
	for _, section := range tpl.Sections {
		if seen[section.No] {
			return Template{}, fmt.Errorf("section duplikat: %d", section.No)
		}
		seen[section.No] = true
	}
	for _, item := range tpl.Items {
		if !seen[item.SectionNo] {
			return Template{}, fmt.Errorf("item %q merujuk section %d yang tidak ada", item.ProcessText, item.SectionNo)
		}
		if item.PageNo == "" || item.PageTitle == "" {
			return Template{}, fmt.Errorf("item %q tanpa halaman", item.ProcessText)
		}
	}
	tpl.Checksum, err = tpl.ComputeChecksum()
	if err != nil {
		return Template{}, err
	}
	return tpl, nil
}

func (t Template) ComputeChecksum() (string, error) {
	copy := t
	copy.Checksum = ""
	raw, err := json.Marshal(copy)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func SeedTemplate(db *gorm.DB, tpl Template, dryRun bool) (SeedResult, error) {
	checksum, err := tpl.ComputeChecksum()
	if err != nil {
		return SeedResult{}, err
	}
	if tpl.Code == "" || tpl.Version <= 0 {
		return SeedResult{}, fmt.Errorf("template code/version wajib")
	}
	if len(tpl.Sections) == 0 || len(tpl.Items) == 0 {
		return SeedResult{}, fmt.Errorf("template kosong")
	}

	var existing templateRow
	err = db.Table("commissioning_templates").
		Where("code = ? AND version = ?", tpl.Code, tpl.Version).
		Take(&existing).Error
	if err == nil {
		if existing.Checksum != checksum {
			return SeedResult{}, fmt.Errorf("template %s v%d sudah ada dengan checksum berbeda; naikkan version", tpl.Code, tpl.Version)
		}
		return SeedResult{
			TemplateID: existing.ID,
			Sections:   len(tpl.Sections),
			Items:      len(tpl.Items),
			Action:     "unchanged",
		}, nil
	}
	if err != gorm.ErrRecordNotFound {
		return SeedResult{}, err
	}
	if dryRun {
		return SeedResult{
			Sections: len(tpl.Sections),
			Items:    len(tpl.Items),
			Action:   "would_create",
		}, nil
	}

	tx := db.Begin()
	if tx.Error != nil {
		return SeedResult{}, tx.Error
	}
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			panic(r)
		}
	}()

	now := time.Now()
	row := templateRow{
		UUID:      newUUID(),
		Code:      tpl.Code,
		Version:   tpl.Version,
		Title:     tpl.Title,
		SourceDoc: tpl.SourceDoc,
		Checksum:  checksum,
		IsActive:  1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := tx.Table("commissioning_templates").Create(&row).Error; err != nil {
		tx.Rollback()
		return SeedResult{}, err
	}

	sectionIDs := map[int]int64{}
	for _, section := range tpl.Sections {
		sectionRow := templateSectionRow{
			TemplateID: row.ID,
			No:         section.No,
			Title:      section.Title,
			SortOrder:  section.SortOrder,
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		if err := tx.Table("commissioning_template_sections").Create(&sectionRow).Error; err != nil {
			tx.Rollback()
			return SeedResult{}, err
		}
		sectionIDs[section.No] = sectionRow.ID
	}

	for _, item := range tpl.Items {
		itemRow := templateItemRow{
			TemplateID:  row.ID,
			SectionID:   sectionIDs[item.SectionNo],
			PageNo:      item.PageNo,
			PageTitle:   item.PageTitle,
			ProcessText: item.ProcessText,
			IsBackfill:  item.IsBackfill,
			SortOrder:   item.SortOrder,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		if err := tx.Table("commissioning_template_items").Create(&itemRow).Error; err != nil {
			tx.Rollback()
			return SeedResult{}, err
		}
	}

	if err := tx.Commit().Error; err != nil {
		return SeedResult{}, err
	}
	return SeedResult{
		TemplateID: row.ID,
		Sections:   len(tpl.Sections),
		Items:      len(tpl.Items),
		Action:     "created",
	}, nil
}

func newUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
