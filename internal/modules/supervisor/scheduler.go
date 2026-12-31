package supervisor

import (
	"context"
	"fmt"
	"log"
	"time"

	"gorm.io/gorm"

	"hris/internal/core"
)

type syncTrigger struct {
	PeriodID   int64
	WorkBaseID int64
	Kind       string
	Key        string
}

// dueTriggers mengembalikan trigger tarik data otomatis yang jatuh pada tanggal
// `now`: tengah periode (start + setengah rentang) dan akhir periode.
func dueTriggers(now time.Time, periods []payPeriod, workBaseIDs []int64) []syncTrigger {
	today := now.Format("2006-01-02")
	out := []syncTrigger{}
	for _, p := range periods {
		start, err1 := time.Parse("2006-01-02", p.Start())
		end, err2 := time.Parse("2006-01-02", p.End())
		if err1 != nil || err2 != nil || end.Before(start) {
			continue
		}
		days := int(end.Sub(start).Hours() / 24)
		mid := start.AddDate(0, 0, days/2).Format("2006-01-02")
		endDate := end.Format("2006-01-02")
		for _, wbID := range workBaseIDs {
			if today == mid {
				out = append(out, syncTrigger{
					PeriodID: p.ID, WorkBaseID: wbID, Kind: "mid",
					Key: fmt.Sprintf("%d:%d:mid:%s", p.ID, wbID, mid),
				})
			}
			if today == endDate {
				out = append(out, syncTrigger{
					PeriodID: p.ID, WorkBaseID: wbID, Kind: "end",
					Key: fmt.Sprintf("%d:%d:end:%s", p.ID, wbID, endDate),
				})
			}
		}
	}
	return out
}

func filterPendingTriggers(triggers []syncTrigger, existing map[string]bool) []syncTrigger {
	out := make([]syncTrigger, 0, len(triggers))
	for _, t := range triggers {
		if existing[t.Key] {
			continue
		}
		out = append(out, t)
	}
	return out
}

type Scheduler struct {
	h        *handler
	interval time.Duration
}

func NewScheduler(d *core.Deps) *Scheduler {
	return &Scheduler{h: &handler{deps: d}, interval: time.Hour}
}

func (h *handler) StartAutoSync(ctx context.Context) {
	(&Scheduler{h: h, interval: time.Hour}).Start(ctx)
}

func (s *Scheduler) Start(ctx context.Context) {
	s.runOnce(ctx, time.Now())
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			s.runOnce(ctx, now)
		}
	}
}

func (s *Scheduler) runOnce(ctx context.Context, now time.Time) {
	h := s.h
	if h == nil || h.deps == nil || h.deps.DB == nil {
		return
	}
	var periods []payPeriod
	if err := h.deps.DB.Table("pay_periods").
		Select("id, name, period_year, period_month, DATE_FORMAT(start_date, '%Y-%m-%d') AS start_date, DATE_FORMAT(end_date, '%Y-%m-%d') AS end_date, is_split").
		Where("deleted_at IS NULL").Scan(&periods).Error; err != nil {
		log.Printf("supervisor scheduler: baca periode: %v", err)
		return
	}
	var wbIDs []int64
	if err := h.deps.DB.Table("work_bases").
		Where("deleted_at IS NULL AND is_active = 1").Pluck("id", &wbIDs).Error; err != nil {
		log.Printf("supervisor scheduler: baca work base: %v", err)
		return
	}
	triggers := dueTriggers(now, periods, wbIDs)
	if len(triggers) == 0 {
		return
	}
	keys := make([]string, 0, len(triggers))
	for _, t := range triggers {
		keys = append(keys, t.Key)
	}
	existing := map[string]bool{}
	var recorded []string
	if err := h.deps.DB.Table("spv_audit_logs").
		Where("action = ? AND batch_id IN ?", "AUTO_PULL", keys).
		Pluck("batch_id", &recorded).Error; err != nil {
		log.Printf("supervisor scheduler: cek dedupe: %v", err)
		return
	}
	for _, k := range recorded {
		if k != "" {
			existing[k] = true
		}
	}
	for _, t := range filterPendingTriggers(triggers, existing) {
		if ctx.Err() != nil {
			return
		}
		periodID := t.PeriodID
		err := h.deps.DB.Transaction(func(tx *gorm.DB) error {
			if _, err := h.pullScope(ctx, tx, pullScope{WorkBaseID: t.WorkBaseID, PayPeriodID: t.PeriodID}, "auto", nil); err != nil {
				return err
			}
			return h.writeAudit(tx, auditEntry{
				WorkBaseID:  t.WorkBaseID,
				PayPeriodID: &periodID,
				Action:      "AUTO_PULL",
				Table:       "spv_batch",
				BatchID:     t.Key,
				Source:      "auto",
				NewValues:   map[string]any{"kind": t.Kind, "key": t.Key},
			})
		})
		if err != nil {
			log.Printf("supervisor scheduler: tarik otomatis %s: %v", t.Key, err)
		}
	}
}
