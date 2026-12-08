package commissioning

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
)

type snapshotPayload struct {
	Session  snapshotSession   `json:"session"`
	Sections []snapshotSection `json:"sections"`
	Items    []snapshotItem    `json:"items"`
	Findings []snapshotFinding `json:"findings"`
}

type snapshotSession struct {
	UUID            string `json:"uuid"`
	TemplateCode    string `json:"template_code"`
	TemplateVersion int    `json:"template_version"`
	Title           string `json:"title"`
	AppVersion      string `json:"app_version"`
	CompanyName     string `json:"company_name"`
	BranchName      string `json:"branch_name"`
}

type snapshotSection struct {
	No        int    `json:"no"`
	Title     string `json:"title"`
	SortOrder int    `json:"sort_order"`
}

type snapshotItem struct {
	PageNo      string `json:"page_no"`
	PageTitle   string `json:"page_title"`
	ProcessText string `json:"process_text"`
	IsBackfill  bool   `json:"is_backfill"`
	SortOrder   int    `json:"sort_order"`
	DevStatus   string `json:"dev_status"`
	DevNote     string `json:"dev_note"`
	HRStatus    string `json:"hr_status"`
	HRNote      string `json:"hr_note"`
}

type snapshotFinding struct {
	Code        string `json:"code"`
	Priority    string `json:"priority"`
	Symptom     string `json:"symptom"`
	Expectation string `json:"expectation"`
	Status      string `json:"status"`
}

func SnapshotHash(s Session, sections []SessionSection, items []SessionItem, findings []Finding) (string, error) {
	sortedSections := append([]SessionSection(nil), sections...)
	sort.Slice(sortedSections, func(i, j int) bool {
		return sortedSections[i].SortOrder < sortedSections[j].SortOrder
	})
	sortedItems := append([]SessionItem(nil), items...)
	sort.Slice(sortedItems, func(i, j int) bool {
		return sortedItems[i].SortOrder < sortedItems[j].SortOrder
	})
	sortedFindings := append([]Finding(nil), findings...)
	sort.Slice(sortedFindings, func(i, j int) bool {
		return sortedFindings[i].Code < sortedFindings[j].Code
	})

	payload := snapshotPayload{
		Session: snapshotSession{
			UUID:            s.UUID,
			TemplateCode:    s.TemplateCode,
			TemplateVersion: s.TemplateVersion,
			Title:           s.Title,
			AppVersion:      s.AppVersion,
			CompanyName:     s.CompanyName,
			BranchName:      s.BranchName,
		},
	}
	for _, section := range sortedSections {
		payload.Sections = append(payload.Sections, snapshotSection{
			No: section.No, Title: section.Title, SortOrder: section.SortOrder,
		})
	}
	for _, item := range sortedItems {
		payload.Items = append(payload.Items, snapshotItem{
			PageNo:      item.PageNo,
			PageTitle:   item.PageTitle,
			ProcessText: item.ProcessText,
			IsBackfill:  item.IsBackfill,
			SortOrder:   item.SortOrder,
			DevStatus:   item.DevStatus,
			DevNote:     item.DevNote,
			HRStatus:    item.HRStatus,
			HRNote:      item.HRNote,
		})
	}
	for _, finding := range sortedFindings {
		payload.Findings = append(payload.Findings, snapshotFinding{
			Code:        finding.Code,
			Priority:    finding.Priority,
			Symptom:     finding.Symptom,
			Expectation: finding.Expectation,
			Status:      finding.Status,
		})
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}
