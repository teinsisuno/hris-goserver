package misc

import (
	"database/sql"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"hris/internal/auth"
	"hris/internal/httpx"
)

var monthPattern = regexp.MustCompile(`^(\d{4})-(0[1-9]|1[0-2])$`)

type mobileEmployee struct {
	ID           int64
	Name         string
	EmployeeCode string
	NIP          sql.NullString
	NIK          sql.NullString
	Photo        sql.NullString
	IsActive     bool
}

func (h *handler) resolveEmployee(r *http.Request) (*mobileEmployee, *httpError) {
	user := auth.UserFrom(r.Context())
	if user == nil {
		return nil, fail(http.StatusUnauthorized, "Unauthenticated.")
	}
	var row mobileEmployee
	err := h.deps.DB.Table("employees").
		Select("id, name, employee_code, nip, nik, photo, is_active").
		Where("user_id = ? AND deleted_at IS NULL", user.ID).Take(&row).Error
	if err != nil {
		return nil, fail(http.StatusForbidden, "Akun ini bukan akun karyawan.")
	}
	if !row.IsActive {
		return nil, fail(http.StatusForbidden, "Akun karyawan sudah tidak aktif.")
	}
	return &row, nil
}

func (h *handler) mobileProfile(w http.ResponseWriter, r *http.Request) {
	employee, herr := h.resolveEmployee(r)
	if herr != nil {
		herr.write(w)
		return
	}

	var profile struct {
		Gender              sql.NullString `gorm:"column:gender"`
		PlaceOfBirth        sql.NullString `gorm:"column:place_of_birth"`
		DateOfBirth         sql.NullTime   `gorm:"column:date_of_birth"`
		Religion            sql.NullString `gorm:"column:religion"`
		BloodType           sql.NullString `gorm:"column:blood_type"`
		Address             sql.NullString `gorm:"column:address"`
		Phone               sql.NullString `gorm:"column:phone"`
		Email               sql.NullString `gorm:"column:email"`
		NPWP                sql.NullString `gorm:"column:npwp"`
		BankName            sql.NullString `gorm:"column:bank_name"`
		BankAccountNumber   sql.NullString `gorm:"column:bank_account_number"`
		BankAccountName     sql.NullString `gorm:"column:bank_account_name"`
		BPJSKesehatan       sql.NullString `gorm:"column:bpjs_kesehatan"`
		BPJSKetenagakerjaan sql.NullString `gorm:"column:bpjs_ketenagakerjaan"`
	}
	_ = h.deps.DB.Table("employee_profiles").
		Select("gender, place_of_birth, date_of_birth, religion, blood_type, address, phone, email, npwp, bank_name, bank_account_number, bank_account_name, bpjs_kesehatan, bpjs_ketenagakerjaan").
		Where("employee_id = ? AND deleted_at IS NULL", employee.ID).Take(&profile).Error

	var history struct {
		DepartmentID     sql.NullInt64  `gorm:"column:department_id"`
		PositionID       sql.NullInt64  `gorm:"column:position_id"`
		EmploymentStatus sql.NullString `gorm:"column:employment_status"`
		StartDate        sql.NullTime   `gorm:"column:start_date"`
	}
	// Prefer the current placement; fall back to the latest closed period so
	// resigned employees still get their last known department/position.
	err := h.deps.DB.Table("employee_work_histories").
		Select("department_id, position_id, employment_status, start_date").
		Where("employee_id = ? AND deleted_at IS NULL AND end_date IS NULL", employee.ID).
		Order("start_date DESC").Order("id DESC").Take(&history).Error
	if err != nil {
		_ = h.deps.DB.Table("employee_work_histories").
			Select("department_id, position_id, employment_status, start_date").
			Where("employee_id = ? AND deleted_at IS NULL", employee.ID).
			Order("start_date DESC").Order("id DESC").Take(&history).Error
	}

	var department, position any
	if history.DepartmentID.Valid {
		var name string
		if err := h.deps.DB.Table("departments").Select("name").
			Where("id = ? AND deleted_at IS NULL", history.DepartmentID.Int64).Scan(&name).Error; err == nil && name != "" {
			department = name
		}
	}
	if history.PositionID.Valid {
		var name string
		if err := h.deps.DB.Table("positions").Select("name").
			Where("id = ? AND deleted_at IS NULL", history.PositionID.Int64).Scan(&name).Error; err == nil && name != "" {
			position = name
		}
	}

	var statusLabel any
	if history.EmploymentStatus.Valid && history.EmploymentStatus.String != "" {
		statusLabel = h.konstantaLabel("employment_status", history.EmploymentStatus.String)
	}

	var baseSalary any
	var salary float64
	if err := h.deps.DB.Table("employee_salaries").Select("gaji_pokok").
		Where("employee_id = ? AND deleted_at IS NULL", employee.ID).
		Order("is_latest DESC").Order("effective_date DESC").Limit(1).Scan(&salary).Error; err == nil && salary > 0 {
		baseSalary = salary
	}

	var photoURL any
	if employee.Photo.Valid && employee.Photo.String != "" {
		photoURL = requestBaseURL(r) + "/storage/" + strings.TrimLeft(employee.Photo.String, "/")
	}

	httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{
		"id":                   employee.ID,
		"name":                 employee.Name,
		"nip":                  nullStr(employee.NIP),
		"nik":                  nullStr(employee.NIK),
		"employee_code":        employee.EmployeeCode,
		"email":                nullStr(profile.Email),
		"phone":                nullStr(profile.Phone),
		"gender":               nullStr(profile.Gender),
		"place_of_birth":       nullStr(profile.PlaceOfBirth),
		"date_of_birth":        dateStr(profile.DateOfBirth),
		"religion":             nullStr(profile.Religion),
		"blood_type":           nullStr(profile.BloodType),
		"address":              nullStr(profile.Address),
		"photo_url":            photoURL,
		"join_date":            dateStr(history.StartDate),
		"employment_status":    statusLabel,
		"department":           department,
		"position":             position,
		"bank_name":            nullStr(profile.BankName),
		"bank_account_number":  nullStr(profile.BankAccountNumber),
		"bank_account_name":    nullStr(profile.BankAccountName),
		"npwp":                 nullStr(profile.NPWP),
		"bpjs_kesehatan":       nullStr(profile.BPJSKesehatan),
		"bpjs_ketenagakerjaan": nullStr(profile.BPJSKetenagakerjaan),
		"base_salary":          baseSalary,
	}})
}

func requestBaseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
		scheme = strings.TrimSpace(strings.Split(proto, ",")[0])
	}
	host := r.Host
	return scheme + "://" + host
}

func (h *handler) konstantaLabel(grup, kode string) any {
	if kode == "" {
		return nil
	}
	var label string
	if err := h.deps.DB.Table("konstanta").Select("label").
		Where("grup = ? AND kode = ? AND is_active = 1", grup, kode).
		Limit(1).Scan(&label).Error; err == nil && label != "" {
		return label
	}
	return kode
}

type attendanceRow struct {
	Date        string         `gorm:"column:date"`
	CheckIn     sql.NullTime   `gorm:"column:check_in"`
	CheckOut    sql.NullTime   `gorm:"column:check_out"`
	ScheduleIn  sql.NullString `gorm:"column:schedule_in"`
	ScheduleOut sql.NullString `gorm:"column:schedule_out"`
	Status      string         `gorm:"column:status"`
	LM          int64          `gorm:"column:lm"`
	Overtime    int64          `gorm:"column:overtime"`
	LateMinutes int64          `gorm:"column:late_minutes"`
}

func (h *handler) loadAttendance(employeeID int64, start, end string) ([]attendanceRow, *httpError) {
	rows := []attendanceRow{}
	err := h.deps.DB.Table("att_prepares").
		Select("DATE_FORMAT(date, '%Y-%m-%d') AS date, check_in, check_out, "+
			"TIME_FORMAT(schedule_in, '%H:%i') AS schedule_in, TIME_FORMAT(schedule_out, '%H:%i') AS schedule_out, "+
			"status, lm, overtime, late_minutes").
		Where("employee_id = ? AND deleted_at IS NULL AND date BETWEEN ? AND ?", employeeID, start, end).
		Order("date ASC").Find(&rows).Error
	if err != nil {
		return nil, fail(http.StatusInternalServerError, "Gagal memuat data kehadiran.")
	}
	return rows, nil
}

func (h *handler) mobileAttendance(w http.ResponseWriter, r *http.Request) {
	employee, herr := h.resolveEmployee(r)
	if herr != nil {
		herr.write(w)
		return
	}
	month := r.URL.Query().Get("month")
	start, end, herr := monthBounds(month)
	if herr != nil {
		herr.write(w)
		return
	}
	normalizedMonth := start[:7]

	rows, herr := h.loadAttendance(employee.ID, start, end)
	if herr != nil {
		herr.write(w)
		return
	}
	leaveTypes := h.leaveTypeNames()

	var hadir, absent, libur, off int64
	var late, overtime, lm int64
	records := make([]httpx.H, 0, len(rows))
	for _, row := range rows {
		status := row.Status
		switch status {
		case "hadir", "lembur":
			hadir++
		case "absent":
			absent++
		case "libur":
			libur++
		case "off":
			off++
		}
		late += row.LateMinutes
		overtime += row.Overtime
		lm += row.LM

		checkIn := any(nil)
		if row.CheckIn.Valid {
			checkIn = row.CheckIn.Time.Format("15:04")
		}
		checkOut := any(nil)
		if row.CheckOut.Valid {
			checkOut = row.CheckOut.Time.Format("15:04")
		}
		records = append(records, httpx.H{
			"date":         row.Date,
			"day_name":     indonesianDayName(row.Date),
			"check_in":     checkIn,
			"check_out":    checkOut,
			"schedule_in":  nullStr(row.ScheduleIn),
			"schedule_out": nullStr(row.ScheduleOut),
			"status":       status,
			"status_label": statusLabel(status, leaveTypes),
			"status_badge": statusBadge(status, leaveTypes),
			"late_minutes": row.LateMinutes,
			"overtime":     row.Overtime,
			"lm":           row.LM,
		})
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"month":         normalizedMonth,
		"employee_name": employee.Name,
		"summary": httpx.H{
			"total_days":             len(rows),
			"hadir":                  hadir,
			"absent":                 absent,
			"libur":                  libur,
			"off":                    off,
			"total_late_minutes":     late,
			"total_overtime_minutes": overtime,
			"total_lm_minutes":       lm,
		},
		"records": records,
	})
}

func (h *handler) mobileAttendanceSummary(w http.ResponseWriter, r *http.Request) {
	employee, herr := h.resolveEmployee(r)
	if herr != nil {
		herr.write(w)
		return
	}
	month := r.URL.Query().Get("month")
	start, end, herr := monthBounds(month)
	if herr != nil {
		herr.write(w)
		return
	}
	normalizedMonth := start[:7]

	rows, herr := h.loadAttendance(employee.ID, start, end)
	if herr != nil {
		herr.write(w)
		return
	}
	var hadir, absent, libur, off, leaveCount, late, overtime, lm int64
	for _, row := range rows {
		switch row.Status {
		case "hadir", "lembur":
			hadir++
		case "absent":
			absent++
		case "libur":
			libur++
		case "off":
			off++
		default:
			leaveCount++
		}
		late += row.LateMinutes
		overtime += row.Overtime
		lm += row.LM
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"month":         normalizedMonth,
		"employee_name": employee.Name,
		"summary": httpx.H{
			"total_work_days":        len(rows),
			"hadir":                  hadir,
			"absent":                 absent,
			"libur":                  libur,
			"off":                    off,
			"leave_count":            leaveCount,
			"total_late_minutes":     late,
			"total_overtime_minutes": overtime,
			"total_lm_minutes":       lm,
		},
	})
}

func monthBounds(raw string) (string, string, *httpError) {
	if strings.TrimSpace(raw) == "" {
		raw = time.Now().Format("2006-01")
	}
	m := monthPattern.FindStringSubmatch(raw)
	if m == nil {
		return "", "", fieldFail("month", "Format bulan tidak valid. Gunakan YYYY-MM (contoh 2026-06).")
	}
	year, _ := strconv.Atoi(m[1])
	month, _ := strconv.Atoi(m[2])
	start := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.Local)
	end := start.AddDate(0, 1, -1)
	return start.Format("2006-01-02"), end.Format("2006-01-02"), nil
}

var indonesianDays = map[time.Weekday]string{
	time.Sunday: "Minggu", time.Monday: "Senin", time.Tuesday: "Selasa",
	time.Wednesday: "Rabu", time.Thursday: "Kamis", time.Friday: "Jumat", time.Saturday: "Sabtu",
}

var indonesianShortDays = map[time.Weekday]string{
	time.Sunday: "Min", time.Monday: "Sen", time.Tuesday: "Sel",
	time.Wednesday: "Rab", time.Thursday: "Kam", time.Friday: "Jum", time.Saturday: "Sab",
}

func indonesianDayName(date string) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return ""
	}
	return indonesianDays[t.Weekday()]
}

func (h *handler) leaveTypeNames() map[string]string {
	rows := []struct {
		Code string
		Name string
	}{}
	_ = h.deps.DB.Table("leave_types").Select("code, name").
		Where("is_active = 1 AND deleted_at IS NULL").Find(&rows).Error
	out := map[string]string{}
	for _, row := range rows {
		out[strings.ToUpper(row.Code)] = row.Name
	}
	return out
}

func statusLabel(status string, leaveTypes map[string]string) string {
	if name, ok := leaveTypes[strings.ToUpper(status)]; ok {
		return name
	}
	switch status {
	case "hadir":
		return "Hadir"
	case "absent":
		return "Absen"
	case "libur":
		return "Libur"
	case "off":
		return "Off"
	case "lembur":
		return "Lembur"
	}
	if status == "" {
		return ""
	}
	r := []rune(status)
	r[0] = []rune(strings.ToUpper(string(r[0])))[0]
	return string(r)
}

func statusBadge(status string, leaveTypes map[string]string) string {
	if _, ok := leaveTypes[strings.ToUpper(status)]; ok {
		return "bg-blue-100 text-blue-800"
	}
	switch status {
	case "hadir":
		return "bg-green-100 text-green-800"
	case "absent":
		return "bg-red-100 text-red-800"
	case "libur":
		return "bg-gray-100 text-gray-800"
	case "off":
		return "bg-gray-200 text-gray-500"
	case "lembur":
		return "bg-amber-100 text-amber-800"
	}
	return "bg-gray-100 text-gray-800"
}

type mobileLoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func nsValue(v sql.NullString) any {
	if v.Valid && v.String != "" {
		return v.String
	}
	return nil
}

func (h *handler) mobileLogin(w http.ResponseWriter, r *http.Request) {
	var req mobileLoginRequest
	if herr := decodeJSON(r, &req); herr != nil {
		herr.write(w)
		return
	}
	if strings.TrimSpace(req.Email) == "" {
		fieldFail("email", "The email field is required.").write(w)
		return
	}
	if req.Password == "" {
		fieldFail("password", "The password field is required.").write(w)
		return
	}

	var user struct {
		ID       int64          `gorm:"column:id"`
		Name     string         `gorm:"column:name"`
		Email    string         `gorm:"column:email"`
		Phone    sql.NullString `gorm:"column:phone"`
		Password string         `gorm:"column:password"`
		IsActive bool           `gorm:"column:is_active"`
	}
	err := h.deps.DB.Table("users").
		Select("id, name, email, phone, password, is_active").
		Where("email = ? AND deleted_at IS NULL", req.Email).
		Take(&user).Error
	if err != nil || !auth.CheckPassword(user.Password, req.Password) {
		fieldFail("email", "Email atau password tidak valid.").write(w)
		return
	}
	if !user.IsActive {
		fieldFail("email", "Akun Anda dinonaktifkan. Hubungi administrator.").write(w)
		return
	}

	var emp struct {
		ID           int64          `gorm:"column:id"`
		Name         string         `gorm:"column:name"`
		EmployeeCode string         `gorm:"column:employee_code"`
		NIP          sql.NullString `gorm:"column:nip"`
		NIK          sql.NullString `gorm:"column:nik"`
		Photo        sql.NullString `gorm:"column:photo"`
		IsActive     bool           `gorm:"column:is_active"`
	}
	err = h.deps.DB.Table("employees").
		Select("id, name, employee_code, nip, nik, photo, is_active").
		Where("user_id = ? AND deleted_at IS NULL", user.ID).
		Take(&emp).Error
	if err != nil {
		fieldFail("email", "Akun ini bukan akun karyawan. Gunakan aplikasi desktop.").write(w)
		return
	}
	if !emp.IsActive {
		fieldFail("email", "Akun karyawan Anda sudah tidak aktif. Hubungi HR.").write(w)
		return
	}

	token, err := h.deps.Auth.CreateToken(user.ID, "mobile-token", 168*time.Hour)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal membuat token.")
		return
	}
	h.deps.Auth.TouchLogin(user.ID, auth.ClientIP(r))

	var place struct {
		Department sql.NullString `gorm:"column:department"`
		Position   sql.NullString `gorm:"column:position"`
		Status     sql.NullString `gorm:"column:status"`
	}
	h.deps.DB.Raw(`SELECT d.name AS department, p.name AS position, wh.employment_status AS status
		FROM employee_work_histories wh
		LEFT JOIN departments d ON d.id = wh.department_id
		LEFT JOIN positions p ON p.id = wh.position_id
		WHERE wh.employee_id = ? AND wh.deleted_at IS NULL
		ORDER BY wh.start_date DESC LIMIT 1`, emp.ID).Scan(&place)

	var joinDate sql.NullString
	h.deps.DB.Raw(`SELECT DATE_FORMAT(MIN(start_date), '%Y-%m-%d')
		FROM employee_work_histories WHERE employee_id = ? AND deleted_at IS NULL`, emp.ID).Scan(&joinDate)

	var photoURL any
	if emp.Photo.Valid && emp.Photo.String != "" {
		photoURL = "http://" + r.Host + "/storage/" + strings.TrimLeft(emp.Photo.String, "/")
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"token": token,
		"user": httpx.H{
			"name":  user.Name,
			"email": user.Email,
			"phone": nsValue(user.Phone),
		},
		"employee": httpx.H{
			"id":                emp.ID,
			"name":              emp.Name,
			"nip":               nsValue(emp.NIP),
			"nik":               nsValue(emp.NIK),
			"employee_code":     emp.EmployeeCode,
			"department":        nsValue(place.Department),
			"position":          nsValue(place.Position),
			"photo_url":         photoURL,
			"join_date":         nsValue(joinDate),
			"employment_status": nsValue(place.Status),
		},
	})
}
