package attendance

// detectShift berlaku untuk SHIFT dan LONGSHIFT.
func detectShift(in detectInput) detectResult { return detectByShiftRange(in) }
