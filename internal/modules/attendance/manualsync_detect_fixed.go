package attendance

// detectFixed memakai aturan dua lapis: scan di window_logs yang masuk range
// check-in/check-out shift, lalu terdekat ke jam kerja.
func detectFixed(in detectInput) detectResult { return detectByShiftRange(in) }
