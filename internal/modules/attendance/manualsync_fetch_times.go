package attendance

import (
	"database/sql"
	"time"
)

type fetchedTimes struct {
	CheckIn, CheckOut *time.Time
	Status            string
}

// resolveFetchedTimes decides the stored times and status for a fetched row.
//
// Without overwrite, filled sides are kept and only empty sides are filled.
// With overwrite, both sides are replaced by the new detection result —
// including becoming empty when detection found nothing. A row with no
// previous data behaves the same in both modes.
func resolveFetchedTimes(hasOld, overwrite bool, oldStatus string, oldIn, oldOut sql.NullTime, detectIn, detectOut *time.Time) fetchedTimes {
	if !hasOld || overwrite {
		return fetchedTimes{
			CheckIn:  detectIn,
			CheckOut: detectOut,
			Status:   fetchRowStatus(detectIn, detectOut),
		}
	}

	in := detectIn
	if oldIn.Valid {
		v := oldIn.Time
		in = &v
	}
	out := detectOut
	if oldOut.Valid {
		v := oldOut.Time
		out = &v
	}

	status := oldStatus
	if !sameOptionalTime(in, oldIn) || !sameOptionalTime(out, oldOut) {
		status = fetchRowStatus(in, out)
	}
	return fetchedTimes{CheckIn: in, CheckOut: out, Status: status}
}

func fetchRowStatus(in, out *time.Time) string {
	if in != nil && out != nil {
		return "draft"
	}
	return "perhatian"
}
