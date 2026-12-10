package employeedata

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"html/template"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// contractPrintView is the data behind the Perjanjian Kerja preview. The
// static wording (pasal-pasal, shift table) follows `docs/template kontrak.pdf`;
// company identity, logo, and the first-party signature come from `companies`
// and `branches`.
type contractPrintView struct {
	ContractNumber string
	CompanyName    string
	CompanyAddress []string
	CompanyPhone   string
	LogoURL        string

	BranchName        string
	BranchAddress     []string
	BranchAddressText string
	PicName           string
	PicPosition       string
	PicTtdURL         string

	EmployeeName    string
	BirthInfo       string
	Nik             string
	EmployeeAddress string
	BankName        string
	Position        string

	StartDate          string
	StartDateShort     string
	EndDate            string
	Duration           string
	BasicSalary        string
	BasicSalaryDecimal string
	SignDate           string
}

// contractPrintTemplateUngaran is the original Perjanjian Kerja document. Its
// static wording (pasal-pasal, shift table) follows `docs/template kontrak.pdf`.
var contractPrintTemplateUngaran = template.Must(template.New("contract-ungaran").Parse(`<!DOCTYPE html>
<html lang="id">
<head>
<meta charset="utf-8">
<title>Perjanjian Kerja - {{.EmployeeName}}</title>
<style>
@page { size: A4 portrait; margin: 6mm 9mm; }
* { box-sizing: border-box; }
body { font-family: Arial, Helvetica, sans-serif; font-size: 6.9pt; color: #000; margin: 0; line-height: 1.15; }
.kop { display: flex; align-items: center; gap: 8px; border-bottom: 2px double #000; padding-bottom: 4px; }
.kop .logo { width: 42px; flex: 0 0 42px; text-align: center; }
.kop .logo img { width: 40px; height: auto; }
.kop .head { flex: 1; text-align: center; }
.kop .name { font-size: 11pt; font-weight: bold; letter-spacing: .3px; }
.kop .tagline { font-size: 9pt; font-weight: bold; }
.kop .addr { font-size: 7.4pt; }
.title { text-align: center; margin: 5px 0 4px; }
.title .t1 { font-size: 11pt; font-weight: bold; text-decoration: underline; }
.title .t2 { font-size: 8.6pt; font-weight: bold; }
.title .no { font-size: 8.6pt; margin-top: 1px; }
p { margin: 2px 0; text-align: justify; }
.roman { margin: 2px 0; }
.roman table { width: 100%; border-collapse: collapse; }
.roman td { vertical-align: top; padding: 0; }
.roman td.mark { width: 15px; }
.roman td.lbl { width: 100px; }
.roman td.colon { width: 9px; }
.note { margin: 1px 0 3px; text-align: justify; }
.pasal { margin-top: 3px; }
.pasal h3 { text-align: center; font-size: 8pt; margin: 4px 0 1px; }
.pasal ol { margin: 1px 0; padding-left: 15px; }
.pasal li { margin: 1px 0; text-align: justify; }
.pasal ol.letter { list-style-type: lower-alpha; }
.kerja-title { text-align: center; font-weight: bold; font-size: 8.4pt; margin: 3px 0 1px; }
.jam-wrap { display: flex; gap: 8px; align-items: flex-start; page-break-inside: avoid; }
table.jam { border-collapse: collapse; font-size: 5.6pt; }
table.jam th, table.jam td { border: 1px solid #000; padding: 0 3px; text-align: center; vertical-align: middle; }
table.jam th { font-weight: bold; }
.sign { margin-top: 6px; width: 100%; border-collapse: collapse; page-break-inside: avoid; }
.sign td { width: 50%; text-align: center; vertical-align: top; font-size: 8.6pt; }
.sign .role { font-weight: bold; }
.sign .space { height: 38px; }
.sign .ttd-img { height: 34px; width: auto; max-width: 140px; }
.sign .nm { font-weight: bold; text-decoration: underline; }
</style>
</head>
<body>
<div class="kop">
  <div class="logo">{{if .LogoURL}}<img src="{{.LogoURL}}" alt="Logo">{{end}}</div>
  <div class="head">
    <div class="name">{{.CompanyName}}</div>
    <div class="tagline">PRINTING FACTORY</div>
    {{range .CompanyAddress}}<div class="addr">{{.}}</div>{{end}}
    {{if .CompanyPhone}}<div class="addr">Telp. : {{.CompanyPhone}}</div>{{end}}
  </div>
</div>

<div class="title">
  <div class="t1">PERJANJIAN KERJA</div>
  <div class="t2">(UNTUK WAKTU TERTENTU)</div>
  <div class="no">NO. {{.ContractNumber}}</div>
</div>

<p>Yang bertanda tangan di bawah ini :</p>

<div class="roman">
<table>
<tr><td class="mark">I</td><td class="lbl">Nama</td><td class="colon">:</td><td>{{.PicName}}</td></tr>
<tr><td class="mark"></td><td class="lbl">Jabatan</td><td class="colon">:</td><td>{{.PicPosition}}</td></tr>
</table>
<div class="note">Dalam hal ini bertindak untuk dan atas nama {{.CompanyName}} yang merupakan Perusahaan bergerak dalam bidang Jasa Printing atau Sablon atau percetakan Kain.</div>
<div class="note">Berkedudukan di {{.BranchAddressText}}, untuk selanjutnya disebut <strong>PIHAK PERTAMA</strong></div>
<table>
<tr><td class="mark">II</td><td class="lbl">Nama Lengkap</td><td class="colon">:</td><td>{{.EmployeeName}}</td></tr>
<tr><td class="mark"></td><td class="lbl">Tempat/Tgl Lahir</td><td class="colon">:</td><td>{{.BirthInfo}}</td></tr>
<tr><td class="mark"></td><td class="lbl">NIK</td><td class="colon">:</td><td>{{.Nik}}</td></tr>
<tr><td class="mark"></td><td class="lbl">Alamat sekarang</td><td class="colon">:</td><td>{{.EmployeeAddress}}</td></tr>
</table>
<div class="note">Dalam perjanjian kerja ini sebagai karyawan, bertindak untuk dan atas nama sendiri, Untuk selanjutnya disebut <strong>PIHAK KEDUA</strong>. Pada hari ini tanggal <strong>{{.StartDate}}</strong> bertempat di Perusahaan {{.CompanyName}} {{.BranchAddressText}}, PIHAK PERTAMA dan PIHAK KEDUA bersama-sama telah sepakat mengadakan Perjanjian Kerja Waktu Tertentu dengan syarat-syarat dan ketentuan sebagai berikut :</div>
</div>

<div class="pasal">
<h3>Pasal 1</h3>
<p>PIHAK PERTAMA menerima PIHAK KEDUA untuk bekerja di {{.CompanyName}} Untuk waktu selama <strong>{{.Duration}} Bulan</strong> terhitung tanggal <strong>{{.StartDate}}</strong> dan berakhir pada <strong>{{.EndDate}}</strong></p>
<ol>
<li>PIHAK PERTAMA akan memperkerjakan PIHAK KEDUA sebagai karyawan yang akan ditempatkan pada bagian <strong>{{.Position}}</strong></li>
<li>Bila dipandang perlu atas pertimbangan dan kepentingan PIHAK PERTAMA, PIHAK KEDUA bersedia ditempatkan dan dipindahkan pada pekerjaan atau jabatan lain dan atau ditempat lain yang ditetapkan oleh PIHAK PERTAMA.</li>
<li>PIHAK KEDUA bersedia melaksanakan pekerjaan yang ditugaskan oleh PIHAK PERTAMA dengan sebaik-baiknya dan penuh tanggung jawab dengan berpedoman pada peraturan-peraturan yang berlaku di lingkungan Perusahaan.</li>
</ol>
</div>

<div class="pasal">
<h3>Pasal 2</h3>
<ol>
<li>PIHAK PERTAMA menetapkan pemberian gaji Pokok kepada PIHAK KEDUA sebesar :
  <div style="padding-left:14px;">- Gaji Pokok&nbsp;&nbsp;: {{.BasicSalary}}</div>
  <div style="padding-left:14px;">Pembayaran dilakukan melalui {{.BankName}}, setiap tanggal 1 awal bulan.</div>
</li>
<li>PIHAK PERTAMA memberikan fasilitas BPJS KESEHATAN, dengan Faskes yang ditunjuk sendiri oleh PIHAK KEDUA apabila PIHAK KEDUA BELUM memiliki fasilitas BPJS KESEHATAN, PIHAK PERTAMA memberikan fasilitas pengobatan kepada PIHAK KEDUA di klinik yang telah bekerjasama dengan Perusahaan.
  <div style="padding-left:14px;">Adapun pengobatan yang ditanggung oleh PIHAK PERTAMA meliputi : <strong>Pengobatan Umum</strong></div>
  <div>Biaya Pengobatan akan ditanggung sesuai dengan ketentuan perusahaan oleh PIHAK PERTAMA. Apabila PIHAK KEDUA berobat ke klinik yang tidak bekerja sama dengan Perusahaan maka biaya pengobatan tidak akan ditanggung oleh PIHAK PERTAMA.</div>
</li>
</ol>
</div>

<div class="pasal">
<h3>PASAL 3</h3>
<p>Waktu Kerja adalah 7 (Tujuh) jam kerja sehari (Senin s/d Jumat) dan 5 (Lima) jam kerja (Sabtu) sehari dalam seminggu dengan ketentuan sebagai berikut :</p>
<div class="kerja-title">JAM KERJA</div>
<div class="jam-wrap">
<table class="jam">
<tr><th colspan="2">SENIN - JUMAT</th><th colspan="2">Jam Istirahat</th><th rowspan="2">Istirahat Lembur</th></tr>
<tr><th>Jadwal</th><th>Jam Kerja</th><th>Normal</th><th>Jumat</th></tr>
<tr><td>I</td><td>06.50 - 14.50</td><td>11.00 - 12.00</td><td>11.30 - 13.00</td><td>16.00 - 16.30</td></tr>
<tr><td></td><td>08.00 - 16.00</td><td>12.00 - 13.00</td><td>11.30 - 13.00</td><td>16.00 - 16.30</td></tr>
<tr><td></td><td>09.00 - 17.00</td><td>12.00 - 13.00</td><td>11.30 - 13.00</td><td>17.00 - 17.30</td></tr>
<tr><td></td><td>10.00 - 18.00</td><td>12.00 - 13.00</td><td>11.30 - 13.00</td><td>18.00 - 18.30</td></tr>
<tr><td>II</td><td>13.50 - 21.50</td><td>17.50 - 18.50</td><td></td><td>21.50 - 22.20</td></tr>
<tr><td></td><td>12.50 - 20.50</td><td>16.50 - 17.50</td><td></td><td>20.50 - 21.20</td></tr>
<tr><td></td><td>11.50 - 19.50</td><td>15.50 - 16.50</td><td></td><td>19.50 - 20.20</td></tr>
<tr><td></td><td>14.50 - 22.50</td><td>18.00 - 19.00</td><td></td><td>Tidak lembur</td></tr>
<tr><td>III</td><td>19.00 - 03.00</td><td>00.00 - 01.00</td><td></td><td>03.00 - 03.30</td></tr>
<tr><td></td><td>22.50 - 06.50</td><td>03.00 - 04.00</td><td></td><td>Tidak lembur</td></tr>
</table>
<table class="jam">
<tr><th colspan="2">SABTU</th><th rowspan="2">Jam Istirahat Normal</th><th rowspan="2">Istirahat Lembur</th></tr>
<tr><th>Jadwal</th><th>Jam Kerja</th></tr>
<tr><td>I</td><td>06.50 - 12.20</td><td>10.30 - 11.00</td><td>12.20 - 12.50</td></tr>
<tr><td></td><td>08.00 - 14.00</td><td>12.00 - 13.00</td><td>14.00 - 14.30</td></tr>
<tr><td>II</td><td>09.20 - 14.50</td><td>12.20 - 12.50</td><td>14.20 - 14.50</td></tr>
<tr><td></td><td>10.20 - 15.50</td><td>13.20 - 13.50</td><td>15.20 - 15.50</td></tr>
<tr><td></td><td>11.20 - 16.50</td><td>14.20 - 14.50</td><td>16.20 - 16.50</td></tr>
<tr><td></td><td>12.20 - 17.50</td><td>15.00 - 15.30</td><td>Tidak lembur</td></tr>
<tr><td></td><td>16.20 - 21.50</td><td>18.00 - 18.30</td><td>21.20 - 22.20</td></tr>
</table>
</div>
<p>Atau waktu kerja lain yang ditentukan kemudian sesuai dengan kebutuhan PIHAK PERTAMA dan berdasarkan penempatan PIHAK KEDUA oleh PIHAK PERTAMA.</p>
</div>

<div class="pasal">
<h3>PASAL 4</h3>
<p>PIHAK KEDUA telah mempunyai masa kerja 12 bulan berturut-turut, maka PIHAK PERTAMA akan memberikan hak cuti tahunan sebanyak 12 hari kerja.</p>
</div>

<div class="pasal">
<h3>PASAL 5</h3>
<p>Kompensasi bagi karyawan PKWT yang menyelesaikan masa kontrak. Uang kompensasi sebagaimana dimaksud diberikan kepada Pekerja/Buruh yang mempunyai masa kerja paling sedikit 1 (satu) bulan secara terus menerus. Dengan perhitungan : Masa Kerja (Bulan) / 12 X Upah Sebulan</p>
</div>

<div class="pasal">
<h3>PASAL 6</h3>
<ol>
<li>Ikatan berdasarkan persetujuan kerja ini dapat diputuskan oleh karyawan atau Perusahaan dengan tenggang waktu pemberitahuan satu bulan sebelumnya dan keinginan untuk itu harus diberitahukan secara tertulis oleh pihak yang berkepentingan kepada pihak lainnya.</li>
<li>Persetujuan kerja ini dapat dihentikan tanpa tenggang waktu jika terdapat alasan sah yang berikut :
  <ol class="letter">
  <li>Kelakuan atau tindakan karyawan yang bertentangan dengan kewajiban yang berdasarkan persetujuan kerja.</li>
  <li>Penyakit yang diderita karyawan dan yang disembunyikan pada saat persetujuan kerja dimulai.</li>
  </ol>
</li>
<li>Pemutusan hubungan kerja terhadap Pekerja/Buruh karena alasan yang bersifat mendesak yang diatur dalam pasal 6 ayat 3 pada peraturan perusahaan, maka pekerja/buruh berhak atas :
  <ol class="letter">
  <li>Uang penggantian hak sesuai ketentuan pasal 40 ayat 1</li>
  <li>Uang pisah yang besarnya diatur dalam peraturan perusahaan</li>
  <li>Uang kompensasi untuk PKWT</li>
  </ol>
</li>
<li>Persetujuan kerja ini ditandatangani oleh kedua belah pihak sebagai bukti persetujuan tanpa paksaan dari pihak manapun dan dalam keadaan sehat jasmani dan rohani.</li>
</ol>
</div>

<p style="margin-top:12px;">Ditandatangani di {{.BranchName}}, pada tanggal : <strong>{{.SignDate}}</strong></p>
<table class="sign">
<tr>
  <td>
    <div class="role">PIHAK PERTAMA</div>
    <div>a/n Perusahaan</div>
    <div class="space">{{if .PicTtdURL}}<img class="ttd-img" src="{{.PicTtdURL}}" alt="Tanda tangan">{{end}}</div>
    <div class="nm">{{.PicName}}</div>
  </td>
  <td>
    <div class="role">PIHAK KEDUA</div>
    <!-- Baris kosong setinggi "a/n Perusahaan" supaya nama kedua pihak
         duduk di baris yang sama. -->
    <div>&nbsp;</div>
    <div class="space"></div>
    <div class="nm">{{.EmployeeName}}</div>
  </td>
</tr>
</table>
</body></html>
`))

// ── template registry ──────────────────────────────────────────────────────

// contractPrintPageKey is the page key of /admin/employees/contracts (route
// name "employees.contracts" under the admin scope). Its `print_templates`
// setting holds the checked template keys.
const contractPrintPageKey = "admin.employees.contracts"

// contractPrintDefaultTemplate is used when nothing (or nothing valid) is
// checked, so printing never yields an empty document.
const contractPrintDefaultTemplate = "ungaran"

type contractPrintTemplate struct {
	Key   string
	Label string
	// Doc is a complete HTML document. Templates must not share CSS class
	// names, so several documents can be concatenated into one print job.
	Doc *template.Template
}

// contractPrintTemplates is the ordered catalog rendered as checkboxes in the
// page settings panel of /admin/employees/contracts.
var contractPrintTemplates = []contractPrintTemplate{
	{Key: "ungaran", Label: "Ungaran", Doc: contractPrintTemplateUngaran},
	{Key: "majalengka", Label: "Majalengka", Doc: contractPrintTemplateMajalengka},
}

// contractPrintSelectedTemplates maps the saved setting onto the catalog: it
// keeps catalog order and ignores unknown keys (a template can be renamed or
// removed without breaking existing rows).
func contractPrintSelectedTemplates(settings map[string]any) []contractPrintTemplate {
	wanted := map[string]bool{}
	for _, key := range contractPrintSettingKeys(settings["print_templates"]) {
		wanted[key] = true
	}

	out := make([]contractPrintTemplate, 0, len(wanted))
	for _, tpl := range contractPrintTemplates {
		if wanted[tpl.Key] {
			out = append(out, tpl)
		}
	}
	if len(out) > 0 {
		return out
	}

	for _, tpl := range contractPrintTemplates {
		if tpl.Key == contractPrintDefaultTemplate {
			return append(out, tpl)
		}
	}
	return out
}

// contractPrintSettingKeys accepts both the JSON shape ([]any from
// encoding/json) and a hand-written []string used in tests.
func contractPrintSettingKeys(value any) []string {
	var out []string
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			if key, ok := item.(string); ok && strings.TrimSpace(key) != "" {
				out = append(out, strings.TrimSpace(key))
			}
		}
	case []string:
		for _, key := range v {
			if strings.TrimSpace(key) != "" {
				out = append(out, strings.TrimSpace(key))
			}
		}
	case string:
		if strings.TrimSpace(v) != "" {
			out = append(out, strings.TrimSpace(v))
		}
	}
	return out
}

// contractPrintSettings reads the saved page settings of the contracts page.
// A missing row means "nothing saved yet", which the caller resolves to the
// default template.
func (h *handler) contractPrintSettings() map[string]any {
	settings := map[string]any{}
	var raw sql.NullString
	h.db().Raw(`SELECT settings FROM page_settings WHERE page_key = ? AND deleted_at IS NULL LIMIT 1`,
		contractPrintPageKey).Scan(&raw)
	if raw.Valid && strings.TrimSpace(raw.String) != "" {
		if err := json.Unmarshal([]byte(raw.String), &settings); err != nil {
			// Rusak/format lama: anggap belum ada pilihan, cetak memakai
			// template default daripada gagal total.
			settings = map[string]any{}
		}
	}
	return settings
}

// contractPrint renders the Perjanjian Kerja preview opened by
// /admin/employees/contracts. Company identity and logo come from `companies`,
// while the signing branch (name, address, PIC, signature image) comes from
// `branches` via the employee's work base, falling back to the first branch.
func (h *handler) contractPrint(w http.ResponseWriter, r *http.Request) {
	empID, _ := pathID(r, "employee")
	cid, ok := pathID(r, "contract")
	if !ok {
		notFound(w)
		return
	}
	c := h.contractByID(cid)
	if c == nil || c.EmployeeID != empID {
		notFound(w)
		return
	}
	emp := h.employeeByID(empID)
	if emp == nil {
		notFound(w)
		return
	}

	var company struct {
		ID      int64          `gorm:"column:id"`
		Name    string         `gorm:"column:name"`
		Address sql.NullString `gorm:"column:address"`
		Phone   sql.NullString `gorm:"column:phone"`
		Logo    sql.NullString `gorm:"column:logo_path"`
	}
	h.db().Table("companies").Select("id, name, address, phone, logo_path").
		Where("deleted_at IS NULL").Order("id").Take(&company)

	var profile struct {
		PlaceOfBirth sql.NullString `gorm:"column:place_of_birth"`
		DateOfBirth  sql.NullString `gorm:"column:date_of_birth"`
		Address      sql.NullString `gorm:"column:address"`
		BankName     sql.NullString `gorm:"column:bank_name"`
	}
	h.db().Table("employee_profiles").
		Select("place_of_birth, DATE_FORMAT(date_of_birth,'%Y-%m-%d') AS date_of_birth, address, bank_name").
		Where("employee_id = ? AND deleted_at IS NULL", empID).Take(&profile)

	hists := h.historiesFor([]int64{empID})[empID]
	hist := hists.effective(c.StartDate)
	if hist == nil {
		hist = hists.latest()
	}

	position := ""
	if hist != nil {
		position = hist.PositionName.String
		if position == "" {
			position = hist.DepartmentName.String
		}
	}
	if position == "" {
		position = "-"
	}

	branch := h.contractPrintBranch(company.ID, hist)

	companyName := strings.ToUpper(strings.TrimSpace(company.Name))
	if companyName == "" {
		companyName = "PERUSAHAAN"
	}
	branchName := printPlaceName(branch.Name)
	if branchName == "" {
		branchName = "-"
	}

	companyAddress := printLines(company.Address)
	if len(companyAddress) == 0 {
		companyAddress = printLines(branch.Address)
	}
	branchAddress := printLines(branch.Address)
	if len(branchAddress) == 0 {
		branchAddress = companyAddress
	}
	companyPhone := strings.TrimSpace(company.Phone.String)
	if companyPhone == "" {
		companyPhone = strings.TrimSpace(branch.Phone.String)
	}

	logoURL := ""
	if company.Logo.Valid && strings.TrimSpace(company.Logo.String) != "" {
		logoURL = "/storage/" + strings.TrimLeft(company.Logo.String, "/")
	}
	picTtdURL := ""
	if branch.PicTtd.Valid && strings.TrimSpace(branch.PicTtd.String) != "" {
		picTtdURL = "/storage/" + strings.TrimLeft(branch.PicTtd.String, "/")
	}
	picName := strings.TrimSpace(branch.PicName.String)
	if picName == "" {
		picName = "-"
	}

	birthInfo := strings.Trim(strings.TrimSpace(profile.PlaceOfBirth.String)+", "+indoDate(profile.DateOfBirth.String), ", ")
	if birthInfo == "" {
		birthInfo = "-"
	}
	nik := strings.TrimSpace(emp.Nik.String)
	if nik == "" {
		nik = "-"
	}
	employeeAddress := strings.TrimSpace(profile.Address.String)
	if employeeAddress == "" {
		employeeAddress = "-"
	}
	bankName := strings.TrimSpace(profile.BankName.String)
	if bankName == "" {
		bankName = "Bank ...................."
	}

	gaji := h.salaryNominalAt(empID, c.StartDate, "GAJI_POKOK")
	gajiText := "Rp. .........................,-"
	if gaji > 0 {
		gajiText = "Rp. " + formatThousands(gaji) + ",-"
	}

	duration := ""
	if c.DurationMonths.Valid && c.DurationMonths.Int64 > 0 {
		duration = strconv.FormatInt(c.DurationMonths.Int64, 10)
	} else if c.EndDate.Valid && c.EndDate.String != "" {
		if months := monthsBetween(c.StartDate, c.EndDate.String); months > 0 {
			duration = strconv.Itoa(months)
		}
	}
	if duration == "" {
		duration = "......"
	}

	endDate := indoDate(c.EndDate.String)
	if endDate == "" {
		endDate = "...................."
	}

	gajiDecimal := "Rp .........................,00"
	if gaji > 0 {
		gajiDecimal = "Rp " + formatDecimalMoney(gaji)
	}

	view := contractPrintView{
		ContractNumber:     c.ContractNumber,
		CompanyName:        companyName,
		CompanyAddress:     companyAddress,
		CompanyPhone:       companyPhone,
		LogoURL:            logoURL,
		BranchName:         branchName,
		BranchAddress:      branchAddress,
		BranchAddressText:  strings.Join(branchAddress, " "),
		PicName:            picName,
		PicPosition:        "Pimpinan Cabang",
		PicTtdURL:          picTtdURL,
		EmployeeName:       emp.Name,
		BirthInfo:          birthInfo,
		Nik:                nik,
		EmployeeAddress:    employeeAddress,
		BankName:           bankName,
		Position:           position,
		StartDate:          indoDate(c.StartDate),
		StartDateShort:     indoDateShort(c.StartDate),
		EndDate:            endDate,
		Duration:           duration,
		BasicSalary:        gajiText,
		BasicSalaryDecimal: gajiDecimal,
		SignDate:           indoDate(c.StartDate),
	}

	// Setiap template yang dicentang di pengaturan halaman dicetak berurutan;
	// satu dokumen memakai satu halaman (page-break di antara dokumen).
	documents := make([][]byte, 0, len(contractPrintTemplates))
	for _, tpl := range contractPrintSelectedTemplates(h.contractPrintSettings()) {
		var buf bytes.Buffer
		if err := tpl.Doc.Execute(&buf, view); err != nil {
			http.Error(w, "Gagal membuat dokumen.", http.StatusInternalServerError)
			return
		}
		documents = append(documents, buf.Bytes())
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	for i, doc := range documents {
		if i > 0 {
			io.WriteString(w, `<div style="page-break-before:always;break-before:page"></div>`)
		}
		_, _ = w.Write(doc)
	}
}

type contractPrintBranchRow struct {
	Name    string         `gorm:"column:name"`
	Address sql.NullString `gorm:"column:address"`
	Phone   sql.NullString `gorm:"column:phone"`
	PicName sql.NullString `gorm:"column:pic_name"`
	PicTtd  sql.NullString `gorm:"column:pic_ttd"`
}

// contractPrintBranch resolves the branch that owns the employee's work base so
// the document is signed by the right branch PIC.
func (h *handler) contractPrintBranch(companyID int64, hist *historyRow) contractPrintBranchRow {
	var branch contractPrintBranchRow
	selectCols := "name, address, phone, pic_name, pic_ttd"

	if hist != nil && hist.WorkBaseID.Valid {
		var branchID sql.NullInt64
		h.db().Table("work_bases").Select("branch_id").
			Where("id = ? AND deleted_at IS NULL", hist.WorkBaseID.Int64).Take(&branchID)
		if branchID.Valid {
			if err := h.db().Table("branches").Select(selectCols).
				Where("id = ? AND deleted_at IS NULL", branchID.Int64).Take(&branch).Error; err == nil {
				return branch
			}
		}
	}

	q := h.db().Table("branches").Select(selectCols).Where("deleted_at IS NULL")
	if companyID > 0 {
		q = q.Where("company_id = ?", companyID)
	}
	q.Order("id").Take(&branch)
	return branch
}

func printLines(v sql.NullString) []string {
	text := strings.TrimSpace(v.String)
	if text == "" {
		return nil
	}
	parts := strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' })
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if line := strings.TrimSpace(part); line != "" {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		out = append(out, text)
	}
	return out
}

// printPlaceName turns an all-caps branch name such as "MAJALENGKA" into
// "Majalengka" so it reads naturally in the signing line.
func printPlaceName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" || name != strings.ToUpper(name) {
		return name
	}
	words := strings.Fields(strings.ToLower(name))
	for i, w := range words {
		r := []rune(w)
		if len(r) > 0 {
			words[i] = strings.ToUpper(string(r[0])) + string(r[1:])
		}
	}
	return strings.Join(words, " ")
}

// indoDateShort writes a date as dd-Mmm-yy (e.g. 05-Dec-26). The Majalengka
// agreement template uses this short form in Pasal 1, so the month names stay
// in the English three-letter style of the source document.
func indoDateShort(date string) string {
	t, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(date), time.Local)
	if err != nil {
		return ""
	}
	months := []string{"", "Jan", "Feb", "Mar", "Apr", "May", "Jun",
		"Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
	return strconv.Itoa(t.Day()) + "-" + months[int(t.Month())] + "-" + strconv.Itoa(t.Year()%100)
}

func indoDate(date string) string {
	t, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(date), time.Local)
	if err != nil {
		return ""
	}
	months := []string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni",
		"Juli", "Agustus", "September", "Oktober", "November", "Desember"}
	return strconv.Itoa(t.Day()) + " " + months[int(t.Month())] + " " + strconv.Itoa(t.Year())
}

// monthsBetween counts whole months between two ISO dates, matching how the
// contract duration is written on the printed agreement.
func monthsBetween(start, end string) int {
	s, err := time.ParseInLocation("2006-01-02", start, time.Local)
	if err != nil {
		return 0
	}
	e, err := time.ParseInLocation("2006-01-02", end, time.Local)
	if err != nil {
		return 0
	}
	months := (e.Year()-s.Year())*12 + int(e.Month()) - int(s.Month())
	if e.Day() < s.Day() {
		months--
	}
	if months < 0 {
		return 0
	}
	return months
}
