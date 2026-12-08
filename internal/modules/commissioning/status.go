package commissioning

import (
	"fmt"
	"strings"
)

const (
	StatusInProgress      = "in_progress"
	StatusReadyToSign     = "ready_to_sign"
	StatusPartiallySigned = "partially_signed"
	StatusCompleted       = "completed"
	StatusCancelled       = "cancelled"
)

const (
	ItemPending = "pending"
	ItemPass    = "pass"
	ItemFail    = "fail"
	ItemNA      = "na"
)

type Gate struct {
	Ready          bool     `json:"ready"`
	DevDone        int      `json:"dev_done"`
	DevTotal       int      `json:"dev_total"`
	HRDone         int      `json:"hr_done"`
	HRTotal        int      `json:"hr_total"`
	FindingsActive int      `json:"findings_active"`
	P0Active       int      `json:"p0_active"`
	P1Active       int      `json:"p1_active"`
	P2Active       int      `json:"p2_active"`
	Problems       []string `json:"problems"`
}

func itemLabel(item SessionItem) string {
	label := item.PageNo
	if label == "" {
		label = fmt.Sprintf("#%d", item.ID)
	}
	text := strings.TrimSpace(item.ProcessText)
	if text == "" {
		return label
	}
	runes := []rune(text)
	if len(runes) > 60 {
		text = string(runes[:57]) + "..."
	}
	return label + " " + text
}

func ValidateItemStatus(status, note string) error {
	switch status {
	case ItemPending, ItemPass, ItemFail:
		return nil
	case ItemNA:
		if strings.TrimSpace(note) == "" {
			return fmt.Errorf("status N/A wajib memiliki catatan alasan")
		}
		return nil
	default:
		return fmt.Errorf("status %q tidak dikenal", status)
	}
}

func EvaluateGate(items []SessionItem, findings []Finding) Gate {
	gate := Gate{
		DevTotal: len(items),
		HRTotal:  len(items),
		Problems: []string{},
	}
	activeByItem := map[int64]bool{}
	for _, finding := range findings {
		if finding.Status == "verified" || finding.Status == "cancelled" {
			continue
		}
		gate.FindingsActive++
		switch finding.Priority {
		case "P0":
			gate.P0Active++
		case "P1":
			gate.P1Active++
		case "P2":
			gate.P2Active++
		}
		activeByItem[finding.SessionItemID] = true
	}

	devPending, hrPending := 0, 0
	var failProblems []string
	for _, item := range items {
		switch item.DevStatus {
		case ItemPass, ItemNA:
			gate.DevDone++
		case ItemPending, "":
			devPending++
		case ItemFail:
			failProblems = append(failProblems, fmt.Sprintf("%s: status Dev masih Gagal", itemLabel(item)))
		}
		switch item.HRStatus {
		case ItemPass, ItemNA:
			gate.HRDone++
		case ItemPending, "":
			hrPending++
		case ItemFail:
			failProblems = append(failProblems, fmt.Sprintf("%s: status HR masih Gagal", itemLabel(item)))
		}
		if (item.DevStatus == ItemFail || item.HRStatus == ItemFail) && !activeByItem[item.ID] {
			failProblems = append(failProblems, fmt.Sprintf("%s: status gagal wajib memiliki temuan aktif", itemLabel(item)))
		}
	}
	if devPending > 0 {
		gate.Problems = append(gate.Problems, fmt.Sprintf("%d item belum diperiksa Dev.", devPending))
	}
	if hrPending > 0 {
		gate.Problems = append(gate.Problems, fmt.Sprintf("%d item belum diperiksa HR.", hrPending))
	}
	gate.Problems = append(gate.Problems, failProblems...)

	if gate.P0Active > 0 {
		gate.Problems = append(gate.Problems, fmt.Sprintf("%d temuan P0 belum selesai/diverifikasi", gate.P0Active))
	}
	if gate.P1Active > 0 {
		gate.Problems = append(gate.Problems, fmt.Sprintf("%d temuan P1 belum selesai/diverifikasi", gate.P1Active))
	}

	gate.Ready = len(gate.Problems) == 0
	return gate
}
