package attendance

import (
	"database/sql"
	"time"
)

type fetchedTimes struct {
	CheckIn, CheckOut *time.Time
	ReviewStatus      string
}

// resolveFetchedTimes decides the stored times and review status for a fetched
// row.
//
// Without overwrite, filled sides are kept and only empty sides are filled.
// With overwrite, both sides are replaced by the new detection result —
// including becoming empty when detection found nothing. A row with no
// previous data behaves the same in both modes.
func resolveFetchedTimes(hasOld, overwrite bool, oldReviewStatus string, oldIn, oldOut sql.NullTime, detectIn, detectOut *time.Time) fetchedTimes {
	if !hasOld || overwrite {
		return fetchedTimes{
			CheckIn:      detectIn,
			CheckOut:     detectOut,
			ReviewStatus: fetchRowReviewStatus(detectIn, detectOut),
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

	review := oldReviewStatus
	if !sameOptionalTime(in, oldIn) || !sameOptionalTime(out, oldOut) {
		review = fetchRowReviewStatus(in, out)
	}
	return fetchedTimes{CheckIn: in, CheckOut: out, ReviewStatus: review}
}

func fetchRowReviewStatus(in, out *time.Time) string {
	if in != nil && out != nil {
		return "lengkap"
	}
	return "perhatian"
}
