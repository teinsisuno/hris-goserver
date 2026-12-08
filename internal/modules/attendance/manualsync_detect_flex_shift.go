package attendance

// detectFlexShift titik sambung aturan khusus FLEX-SHIFT hari libur/Minggu.
func detectFlexShift(in detectInput) detectResult { return detectByShiftRange(in) }
