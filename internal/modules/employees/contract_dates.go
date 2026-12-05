package employees

import (
	"fmt"
	"time"
)

// contractEndDate returns the inclusive end date of a contract: the same
// day-of-month as the start, shifted by duration months. The next contract
// starts the day after this date. When the target month is shorter, the last
// day of that month is used (31 Jan + 1 month = 28/29 Feb).
func contractEndDate(start string, months int) (string, error) {
	if months <= 0 {
		return "", fmt.Errorf("durasi kontrak harus lebih dari 0 bulan")
	}
	t, err := time.Parse("2006-01-02", start)
	if err != nil {
		return "", err
	}
	y, m, d := t.Date()
	firstOfTarget := time.Date(y, m+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	lastDay := firstOfTarget.AddDate(0, 1, -1).Day()
	if d > lastDay {
		d = lastDay
	}
	return time.Date(firstOfTarget.Year(), firstOfTarget.Month(), d, 0, 0, 0, 0, time.UTC).
		Format("2006-01-02"), nil
}

func nextContractStart(end string) (string, error) {
	t, err := time.Parse("2006-01-02", end)
	if err != nil {
		return "", err
	}
	return t.AddDate(0, 0, 1).Format("2006-01-02"), nil
}
