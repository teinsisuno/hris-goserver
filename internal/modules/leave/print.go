package leave

import (
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hris/internal/httpx"
)

type printItem struct {
	Label    string
	Selected bool
}

type printIzin struct {
	Label    string
	Jam      string
	Selected bool
}

type printData struct {
	CompanyName  string
	LogoURL      string
	TglEfektif   string
	NoDokumen    string
	EmployeeName string
	DeptPos      string
	TanggalMasuk string
	Col1         []printItem
	Col2         []printItem
	Izin         []printIzin
	StartDate    string
	SisaLabel    string
	SisaValue    string
	Deadline     string
	Applicant    string
}

var printTemplate = template.Must(template.New("print").Parse(`<!DOCTYPE html>
<html lang="id">
<head>
<meta charset="utf-8">
<title>Form Cuti - {{.EmployeeName}}</title>
<style>
@page { size: A4; margin: 9mm 11mm; }
* { margin: 0; padding: 0; box-sizing: border-box; }
body { font-family: Arial, Helvetica, sans-serif; font-size: 10pt; color: #000; line-height: 1.35; }
.form-wrapper { border: 1.5px solid #000; padding: 10px; }
.hdr-table { width: 100%; border-collapse: collapse; border: 1.5px solid #000; margin-bottom: 10px; }
.hdr-table td { border: 1.2px solid #000; padding: 3px 5px; font-weight: bold; font-size: 9pt; text-transform: uppercase; text-align: center; vertical-align: middle; }
.hdr-table .pt-cell { text-align: left; font-size: 10pt; padding-left: 12px; width: 38%; line-height: 1.4; }
.hdr-table .logo-inline { display: inline-block; width: 24px; height: 24px; background: radial-gradient(circle at 35% 35%, #fcd34d, #f59e0b 55%, #b45309); border-radius: 50%; vertical-align: middle; margin-right: 6px; }
.hdr-table .form-box { font-size: 10pt; line-height: 1.3; }
.hdr-table .form-box .f1 { font-size: 10pt; }
.hdr-table .form-box .f2 { font-size: 12pt; }
.emp-section { margin: 9px 0 5px; }
.emp-section .intro { font-size: 10pt; margin-bottom: 4px; }
.emp-table { width: 100%; border-collapse: collapse; border: 1.2px solid #000; }
.emp-table td { border: 1px solid #000; padding: 4px 6px; font-size: 10pt; vertical-align: middle; }
.emp-table .lbl { width: 135px; font-weight: normal; background: #fafafa; }
.emp-table .val { font-weight: bold; }
.cuti-title { font-size: 10.5pt; margin: 12px 0 5px; }
.cuti-grid { display: flex; gap: 10px; border: 1.2px solid #000; padding: 6px 8px; }
.cuti-col { flex: 1; }
.cuti-item { display: flex; align-items: flex-start; gap: 4px; margin-bottom: 3px; font-size: 8.5pt; text-transform: uppercase; line-height: 1.25; }
.cuti-item .box { width: 10px; height: 10px; border: 1.5px solid #000; flex-shrink: 0; margin-top: 1px; }
.cuti-item.selected .box { background: #000; }
.cuti-sub { font-size: 8pt; text-transform: none; margin-left: 14px; border-bottom: 1px solid #000; display: inline-block; min-width: 140px; margin-top: -1px; margin-bottom: 4px; }
.date-section { margin: 10px 0 4px; font-size: 10pt; }
.date-table { width: 100%; border-collapse: collapse; border: 1.2px solid #000; }
.date-table td { border: 1px solid #000; padding: 5px 8px; font-size: 10pt; vertical-align: middle; }
.date-table .val { font-weight: bold; text-align: center; min-width: 80px; }
.disclaimer { font-size: 9pt; margin: 10px 0 14px; }
.sig-table { width: 100%; border-collapse: collapse; border: 1.5px solid #000; margin-bottom: 10px; }
.sig-table td { border: 1.2px solid #000; text-align: center; font-weight: bold; font-size: 10pt; text-transform: uppercase; padding: 5px 6px; width: 33.33%; }
.sig-table .sig-space { height: 52px; font-weight: normal; text-transform: none; vertical-align: bottom; padding-bottom: 6px; font-size: 8.5pt; }
.footer-note { margin-top: 6px; background: #fef08a; border: 1px solid #e5e07b; padding: 5px 10px; font-size: 9pt; font-style: italic; }
.footer-note .b { font-weight: bold; font-style: italic; }
.footer-note .red { color: #dc2626; font-weight: bold; font-style: italic; }
@media print { body { -webkit-print-color-adjust: exact; print-color-adjust: exact; } }
</style>
</head>
<body>
<div class="form-wrapper">
<table class="hdr-table">
<tr>
<td colspan="3" rowspan="2" class="pt-cell" style="text-align:center;">
{{if .LogoURL}}<img src="{{.LogoURL}}" style="display:block;width:40px;height:40px;border-radius:50%;margin:0 auto 4px;" alt="">{{else}}<span class="logo-inline" style="display:block;margin:0 auto 3px;"></span>{{end}}
<span style="font-size:10pt;">{{.CompanyName}}</span>
</td>
<td colspan="5" class="form-box"><div class="f1">FORMULIR</div><div class="f2">PERMOHONAN CUTI</div></td>
</tr>
<tr>
<td>TGL&nbsp;EFEKTIF</td><td>{{.TglEfektif}}</td><td>NO&nbsp;DOKUMEN</td><td colspan="2" style="font-size:9.5pt;">{{.NoDokumen}}</td>
</tr>
</table>

<div class="emp-section">
<div class="intro">Dengan ini saya,</div>
<table class="emp-table">
<tr><td class="lbl">Nama Lengkap</td><td class="val">: {{.EmployeeName}}</td></tr>
<tr><td class="lbl">Bagian / Jabatan</td><td class="val">: {{.DeptPos}}</td></tr>
<tr><td class="lbl">Tanggal Masuk</td><td class="val">: {{.TanggalMasuk}}</td></tr>
</table>
</div>

<div class="cuti-title">Mengajukan Permohonan Cuti :</div>
<div class="cuti-grid">
<div class="cuti-col">
{{range .Col1}}<div class="cuti-item{{if .Selected}} selected{{end}}"><div class="box"></div><span>{{.Label}}</span></div>{{end}}
</div>
<div class="cuti-col">
{{range .Col2}}<div class="cuti-item{{if .Selected}} selected{{end}}"><div class="box"></div><span>{{.Label}}</span></div>{{end}}
</div>
<div class="cuti-col">
{{range .Izin}}<div class="cuti-item{{if .Selected}} selected{{end}}"><div class="box"></div><span>{{.Label}}</span></div>{{if .Jam}}<div class="cuti-sub">{{.Jam}} .......................</div>{{end}}{{end}}
</div>
</div>

<div class="date-section">
<table class="date-table">
<tr>
<td style="width:35%;">Terhitung mulai tanggal</td><td class="val">{{.StartDate}}</td>
<td style="width:35%;">{{.SisaLabel}}</td><td class="val">: {{.SisaValue}}</td>
</tr>
</table>
</div>

<div class="disclaimer">Hak ini diberikan hanya untuk karyawan tersebut diatas</div>

<table class="sig-table">
<tr><td>PEMOHON</td><td>SUPERVISOR / MANAGER</td><td>HRD</td></tr>
<tr><td class="sig-space">{{.Applicant}}</td><td class="sig-space"></td><td class="sig-space"></td></tr>
</table>

<div class="footer-note">
<span class="b">Note :</span> Maksimal paling lambat diserahkan kembali ke <span class="b">HRD</span> sebelum tanggal: <span class="red">{{.Deadline}}</span>
</div>
</div>
<script>window.onload = function() { window.print(); }</script>
</body>
</html>`))

func (h *handler) printForm(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePathID(r, "id")
	if !ok {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	req := h.service().findRequest(id)
	if req == nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	svc := h.service()
	svc.hydrateRequest(req, true, false)
	typ := req.LeaveType
	if typ == nil {
		httpx.Err(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}

	companyName := "PT KEMILAU UNGARAN SUKSES"
	logoURL := ""
	var company struct {
		Name     *string `gorm:"column:name"`
		LogoPath *string `gorm:"column:logo_path"`
	}
	if err := h.db().Table("companies").Select("name, logo_path").Where("deleted_at IS NULL").Take(&company).Error; err == nil {
		if company.Name != nil && strings.TrimSpace(*company.Name) != "" {
			companyName = strings.ToUpper(*company.Name)
		}
		if company.LogoPath != nil && *company.LogoPath != "" {
			logoURL = "/storage/" + strings.TrimPrefix(*company.LogoPath, "/")
		}
	}

	nama := ""
	joinDate := ""
	deptPos := ""
	if req.Employee != nil {
		nama = strings.ToUpper(req.Employee.Name)
		if req.Employee.Department != nil && req.Employee.Position != nil {
			deptPos = strings.ToUpper(strings.Trim(req.Employee.Department.Name+" / "+req.Employee.Position.Name, " /"))
		} else if req.Employee.Department != nil {
			deptPos = strings.ToUpper(req.Employee.Department.Name)
		} else if req.Employee.Position != nil {
			deptPos = strings.ToUpper(req.Employee.Position.Name)
		}
		if req.Employee.JoinDate.Valid {
			joinDate = req.Employee.JoinDate.Time.Format("02/01/2006")
		}
	}

	tanggalMasuk := "_________________"
	if tanggal := noteTanggalMasuk(req); tanggal != "" {
		if t, ok := parseDate(tanggal); ok {
			tanggalMasuk = t.Format("02/01/2006")
		}
	} else if target := noteTanggalMasuk(req); target != "" {
		tanggalMasuk = target
	} else if joinDate != "" {
		tanggalMasuk = joinDate
	}

	sisaLabel, sisaValue := printSisaInfo(typ, req.SisaCuti)
	docNo := ""
	if req.DocumentNumber != nil {
		docNo = *req.DocumentNumber
	}
	if docNo == "" {
		// A pending request has no final number yet. Showing a generated number
		// here made reprints disagree with the database; approve persists it.
		if req.Status == "approved" {
			docNo = svc.generateDocumentNumber(h.db(), req, typ)
		} else {
			docNo = "DRAFT"
		}
	}

	selName := strings.ToUpper(typ.Name)
	col1 := []printItem{}
	for _, l := range []string{"TAHUNAN", "MENIKAH/MENIKAHKAN ANAK", "KHITAN/ BAPTIS", "MELAHIRKAN/ KEGUGURAN"} {
		col1 = append(col1, printItem{Label: l, Selected: chkSel(l, selName)})
	}
	col2 := []printItem{}
	for _, l := range []string{"KEMATIAN (KELUARGA / ANGGOTA SERUMAH / SAUDARA)", "SAKIT", "HAID", "CUTI IBADAH"} {
		col2 = append(col2, printItem{Label: l, Selected: chkSel(l, selName)})
	}
	izinItems := []printIzin{
		{Label: "IZIN TIDAK MASUK"},
		{Label: "IZIN MASUK SIANG", Jam: "Jam masuk"},
		{Label: "IZIN 1/2 HK/Pulang", Jam: "Jam masuk/Pulang"},
		{Label: "IZIN TERLAMBAT", Jam: "Jam masuk"},
	}
	for i := range izinItems {
		izinItems[i].Selected = chkSel(izinItems[i].Label, selName)
	}

	startFormatted := req.StartDate.Time.Format("02/01/2006")
	deadline := req.StartDate.Time.AddDate(0, 0, -1).Format("02/01/2006")

	data := printData{
		CompanyName:  companyName,
		LogoURL:      logoURL,
		TglEfektif:   time.Now().Format("02/01/2006"),
		NoDokumen:    docNo,
		EmployeeName: nama,
		DeptPos:      deptPos,
		TanggalMasuk: tanggalMasuk,
		Col1:         col1,
		Col2:         col2,
		Izin:         izinItems,
		StartDate:    startFormatted,
		SisaLabel:    sisaLabel,
		SisaValue:    sisaValue,
		Deadline:     deadline,
		Applicant:    nama,
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = printTemplate.Execute(w, data)
}

// printSisaInfo renders the "Sisa ..." row of the printed form. The label
// follows the request's leave type; only quota-managed (decrement) types have
// a numeric balance, everything else has no balance and prints "none".
func printSisaInfo(typ *LeaveType, sisa *float64) (label, value string) {
	label = "Sisa " + typ.Name
	if !typ.consumesBalance() {
		return label, "none"
	}
	balance := float64(0)
	if sisa != nil {
		balance = *sisa
	}
	return label, strconv.FormatFloat(balance, 'f', -1, 64)
}

func noteTanggalMasuk(req *LeaveRequest) string {
	if len(req.Note) == 0 {
		return ""
	}
	var note map[string]any
	if jsonUnmarshal(req.Note, &note) != nil {
		return ""
	}
	if s, ok := note["tanggal_masuk"].(string); ok {
		return s
	}
	return ""
}

func chkSel(label, selName string) bool {
	strip := func(s string) string {
		s = strings.ToUpper(s)
		s = strings.ReplaceAll(s, "CUTI ", "")
		s = strings.ReplaceAll(s, "IZIN ", "")
		return s
	}
	aL := strip(label)
	bL := strip(selName)
	if aL == bL {
		return true
	}
	if strings.Contains(selName, label) {
		return true
	}
	if strings.Contains(label, bL) {
		return true
	}
	if strings.Contains(label, "MENIKAH") && strings.Contains(selName, "MENIKAH") {
		return true
	}
	if (strings.Contains(label, "KEMATIAN") || strings.Contains(label, "MENINGGAL")) &&
		(strings.Contains(selName, "KEMATIAN") || strings.Contains(selName, "MENINGGAL")) {
		return true
	}
	return false
}
