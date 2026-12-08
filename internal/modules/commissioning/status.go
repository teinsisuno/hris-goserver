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

	for _, item := range items {
		if item.DevStatus == ItemPass || item.DevStatus == ItemNA {
			gate.DevDone++
		}
		if item.HRStatus == ItemPass || item.HRStatus == ItemNA {
			gate.HRDone++
		}
		if item.DevStatus == ItemPending || item.DevStatus == "" {
			gate.Problems = append(gate.Problems, fmt.Sprintf("Item %d: pemeriksaan Dev belum diisi", item.ID))
		}
		if item.HRStatus == ItemPending || item.HRStatus == "" {
			gate.Problems = append(gate.Problems, fmt.Sprintf("Item %d: pemeriksaan HR belum diisi", item.ID))
		}
		if (item.DevStatus == ItemFail || item.HRStatus == ItemFail) && !activeByItem[item.ID] {
			gate.Problems = append(gate.Problems, fmt.Sprintf("Item %d: status gagal wajib memiliki temuan aktif", item.ID))
		}
	}

	if gate.P0Active > 0 {
		gate.Problems = append(gate.Problems, fmt.Sprintf("%d temuan P0 belum selesai/diverifikasi", gate.P0Active))
	}
	if gate.P1Active > 0 {
		gate.Problems = append(gate.Problems, fmt.Sprintf("%d temuan P1 belum selesai/diverifikasi", gate.P1Active))
	}

	gate.Ready = len(gate.Problems) == 0
	return gate
}
