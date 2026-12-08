package employeedata

import (
	"database/sql"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

// Export kompensasi PKWT mengikuti format buku kerja lama (3 sheet):
//
//	KOMPENSASI    — satu blok per kelompok pembayaran, total di bawah
//	TRANSFER BANK — daftar transfer siap unggah ke bank
//	RESUME        — rekap per posisi + ringkasan pembayaran
//
// Bentuk ini disalin dari berkas acuan data-sample/kompensasi_2026_12.xlsx
// supaya hasil ekspor bisa langsung dipakai tim HRD tanpa dirapikan lagi.

const compRpFormat = `"Rp " #,##0;"Rp "-#,##0;"Rp -"`

// compCell menggabungkan nama kolom dan nomor baris.
func compCell(col string, row int) string {
	return col + strconv.Itoa(row)
}

func compPtrStr(v string) *string     { return &v }
func compPtrInt(v int) *int           { return &v }
func compPtrFloat(v float64) *float64 { return &v }

func compBorders(color string) []excelize.Border {
	return []excelize.Border{
		{Type: "left", Color: color, Style: 1},
		{Type: "right", Color: color, Style: 1},
		{Type: "top", Color: color, Style: 1},
		{Type: "bottom", Color: color, Style: 1},
	}
}

func compFill(color string) excelize.Fill {
	return excelize.Fill{Type: "pattern", Color: []string{color}, Pattern: 1}
}

func compAlign(horizontal, vertical string) *excelize.Alignment {
	return &excelize.Alignment{Horizontal: horizontal, Vertical: vertical}
}

// compFont menulis atribut font secara eksplisit supaya nama/ukuran/warna sama
// dengan berkas acuan, tidak bergantung pada font default workbook.
func compFont(name string, size float64, bold bool, color string) *excelize.Font {
	return &excelize.Font{Family: name, Size: size, Bold: bold, Color: color}
}

// compDMY mengubah tanggal ISO (Y-m-d) menjadi dd-mm-yyyy seperti berkas acuan.
func compDMY(v string) string {
	if v == "" {
		return ""
	}
	if t, err := time.Parse("2006-01-02", v); err == nil {
		return t.Format("02-01-2006")
	}
	return v
}

func compDash(v string) string {
	if strings.TrimSpace(v) == "" {
		return "-"
	}
	return v
}

func setCompStr(f *excelize.File, sheet, cell, value string) {
	if value == "" {
		return
	}
	_ = f.SetCellStr(sheet, cell, value)
}

type compExportRow struct {
	Name        string
	AccountName string
	Norek       string
	BankName    string
	Cabang      string
	StartDate   string
	EndDate     string
	GajiPokok   float64
	Duration    int
	TotalRaw    float64
	Pembulatan  float64
	Potongan    float64
	Terima      float64
	PaidAt      string
	Group       string
	Gender      string
	Position    string
}

type compWorkbookData struct {
	WorkBaseName string
	CompanyName  string
	Period       *payPeriod
	Rows         []compExportRow
}

type compExportEmployee struct {
	ID          int64          `gorm:"column:id"`
	Name        string         `gorm:"column:name"`
	Norek       sql.NullString `gorm:"column:bank_account_number"`
	Bank        sql.NullString `gorm:"column:bank_name"`
	Cabang      sql.NullString `gorm:"column:bank_cabang"`
	AccountName sql.NullString `gorm:"column:bank_account_name"`
	Gender      sql.NullString `gorm:"column:gender"`
}

// compExportEmployees mengambil data bank + gender sekali jalan untuk daftar
// karyawan yang ikut diekspor.
func (h *handler) compExportEmployees(ids []int64) map[int64]compExportEmployee {
	out := map[int64]compExportEmployee{}
	if len(ids) == 0 {
		return out
	}
	var rows []compExportEmployee
	h.db().Table("employees e").
		Select(`e.id, e.name, ep.bank_account_number, ep.bank_name, ep.bank_cabang,
			ep.bank_account_name, ep.gender`).
		Joins("LEFT JOIN employee_profiles ep ON ep.employee_id = e.id AND ep.deleted_at IS NULL").
		Where("e.id IN ? AND e.deleted_at IS NULL", ids).
		Scan(&rows)
	for _, row := range rows {
		out[row.ID] = row
	}
	return out
}

type compStyles struct {
	title        int
	sectionHead  int
	sectionLeft  int
	dataCenter   int
	dataCenterNo int
	dataLeft     int
	dataText     int
	dataMoney    int
	totalCenter  int
	totalRight   int
	totalMoney   int

	bankHeader   int
	bankLeft     int
	bankNorek    int
	bankMoney    int
	bankLeftAlt  int
	bankNorekAlt int
	bankMoneyAlt int

	resTitle       int
	resCompany     int
	resYear        int
	resMonth       int
	resHeader      int
	resCenter      int
	resLeft        int
	resMoney       int
	resTotalCenter int
	resTotalRight  int
	resTotalMoney  int

	summaryTitle int
	summaryLabel int
	summaryMoney int
}

func newCompStyles(f *excelize.File) *compStyles {
	s := &compStyles{}
	newStyle := func(style *excelize.Style) int {
		id, _ := f.NewStyle(style)
		return id
	}

	s.title = newStyle(&excelize.Style{
		Font:      compFont("Calibri", 14, true, "000000"),
		Alignment: compAlign("center", "center"),
	})
	s.sectionHead = newStyle(&excelize.Style{
		Font:      compFont("Calibri", 10, true, "000000"),
		Fill:      compFill("D9E2F3"),
		Border:    compBorders("000000"),
		Alignment: compAlign("center", "center"),
	})
	s.sectionLeft = newStyle(&excelize.Style{
		Font:      compFont("Calibri", 10, true, "000000"),
		Fill:      compFill("D9E2F3"),
		Border:    compBorders("000000"),
		Alignment: compAlign("left", "center"),
	})
	data := func(font *excelize.Font, numFmt int, horizontal string) int {
		return newStyle(&excelize.Style{
			Font:      font,
			NumFmt:    numFmt,
			Border:    compBorders("000000"),
			Alignment: compAlign(horizontal, "center"),
		})
	}
	body := compFont("Calibri", 11, false, "000000")
	s.dataCenter = data(body, 0, "center")
	s.dataCenterNo = data(body, 3, "center")
	s.dataLeft = data(body, 0, "left")
	s.dataText = data(body, 49, "center")
	s.dataMoney = data(body, 3, "right")

	total := func(numFmt int, horizontal string) int {
		return newStyle(&excelize.Style{
			Font:      compFont("Calibri", 10, true, "000000"),
			NumFmt:    numFmt,
			Fill:      compFill("FFF2CC"),
			Border:    compBorders("000000"),
			Alignment: compAlign(horizontal, "center"),
		})
	}
	s.totalCenter = total(0, "center")
	s.totalRight = total(0, "right")
	s.totalMoney = total(3, "right")

	s.bankHeader = newStyle(&excelize.Style{
		Font:      compFont("Calibri", 11, true, "FFFFFF"),
		Fill:      compFill("1F4E79"),
		Border:    compBorders("B0B0B0"),
		Alignment: compAlign("center", "center"),
	})
	bank := func(font *excelize.Font, numFmt int, horizontal string, fillColor string) int {
		style := &excelize.Style{
			Font:      font,
			NumFmt:    numFmt,
			Border:    compBorders("B0B0B0"),
			Alignment: compAlign(horizontal, "center"),
		}
		if fillColor != "" {
			style.Fill = compFill(fillColor)
		}
		return newStyle(style)
	}
	bankFont := compFont("Calibri", 10, false, "333333")
	norekFont := compFont("Consolas", 10, false, "333333")
	s.bankLeft = bank(bankFont, 0, "left", "")
	s.bankNorek = bank(norekFont, 49, "left", "")
	s.bankMoney = bank(bankFont, 1, "right", "")
	s.bankLeftAlt = bank(bankFont, 0, "left", "F2F7FB")
	s.bankNorekAlt = bank(norekFont, 49, "left", "F2F7FB")
	s.bankMoneyAlt = bank(bankFont, 1, "right", "F2F7FB")

	s.resTitle = newStyle(&excelize.Style{
		Font:      compFont("Calibri", 14, true, "1F4E79"),
		Alignment: compAlign("center", "center"),
	})
	s.resCompany = newStyle(&excelize.Style{
		Font:      compFont("Calibri", 11, true, "000000"),
		Alignment: compAlign("center", "bottom"),
	})
	s.resYear = newStyle(&excelize.Style{
		Font:      compFont("Calibri", 10, false, "000000"),
		Alignment: compAlign("center", "bottom"),
	})
	s.resMonth = newStyle(&excelize.Style{
		Font:      compFont("Calibri", 11, true, "000000"),
		Alignment: compAlign("center", "bottom"),
	})
	s.resHeader = newStyle(&excelize.Style{
		Font:      compFont("Calibri", 10, true, "FFFFFF"),
		Fill:      compFill("1F4E79"),
		Border:    compBorders("B0B0B0"),
		Alignment: compAlign("center", "center"),
	})
	res := func(bold bool, rupiah bool, horizontal string, fillColor string) int {
		style := &excelize.Style{
			Font:      compFont("Calibri", 10, bold, "000000"),
			Border:    compBorders("B0B0B0"),
			Alignment: compAlign(horizontal, "center"),
		}
		if rupiah {
			style.CustomNumFmt = compPtrStr(compRpFormat)
		}
		if fillColor != "" {
			style.Fill = compFill(fillColor)
		}
		return newStyle(style)
	}
	s.resCenter = res(false, false, "center", "")
	s.resLeft = res(false, false, "left", "")
	s.resMoney = res(false, true, "right", "")
	s.resTotalCenter = res(true, false, "center", "D6E4F0")
	s.resTotalRight = res(true, false, "right", "D6E4F0")
	s.resTotalMoney = res(true, true, "right", "D6E4F0")

	s.summaryTitle = newStyle(&excelize.Style{
		Font:      compFont("Calibri", 10, true, "000000"),
		Alignment: compAlign("left", "bottom"),
	})
	s.summaryLabel = newStyle(&excelize.Style{
		Font:      compFont("Calibri", 10, false, "000000"),
		Alignment: compAlign("left", "center"),
	})
	s.summaryMoney = newStyle(&excelize.Style{
		Font:         compFont("Calibri", 10, true, "000000"),
		CustomNumFmt: compPtrStr(compRpFormat),
		Alignment:    compAlign("right", "center"),
	})
	return s
}

// writeCompensationWorkbook menyusun tiga sheet dan mengirimkannya sebagai unduhan.
func writeCompensationWorkbook(w http.ResponseWriter, filename string, data compWorkbookData) error {
	f := excelize.NewFile()
	defer f.Close()
	s := newCompStyles(f)

	_ = f.SetSheetName("Sheet1", "KOMPENSASI")
	if _, err := f.NewSheet("TRANSFER BANK"); err != nil {
		return err
	}
	if _, err := f.NewSheet("RESUME"); err != nil {
		return err
	}

	for _, sheet := range []string{"KOMPENSASI", "TRANSFER BANK", "RESUME"} {
		_ = f.SetSheetProps(sheet, &excelize.SheetPropsOptions{
			DefaultRowHeight: compPtrFloat(14.4),
		})
	}

	writeCompKompensasiSheet(f, s, data)
	writeCompBankSheet(f, s, data)
	writeCompResumeSheet(f, s, data)

	if idx, err := f.GetSheetIndex("KOMPENSASI"); err == nil {
		f.SetActiveSheet(idx)
	}

	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "no-store")
	return f.Write(w)
}

// ── sheet KOMPENSASI ──────────────────────────────────────────────────────

func writeCompKompensasiSheet(f *excelize.File, s *compStyles, data compWorkbookData) {
	const sheet = "KOMPENSASI"

	widths := []float64{5, 28, 22, 12, 14, 12, 12, 12, 8, 14, 12, 14, 14}
	for i, width := range widths {
		col, _ := excelize.ColumnNumberToName(i + 1)
		_ = f.SetColWidth(sheet, col, col, width)
	}

	workBase := strings.ToUpper(strings.TrimSpace(data.WorkBaseName))
	title := "KOMPENSASI"
	if workBase != "" {
		title += " " + workBase
	}
	if data.Period != nil && data.Period.Name != "" {
		title += " " + data.Period.Name
	}
	_ = f.SetCellStr(sheet, "A1", title)
	_ = f.MergeCell(sheet, "A1", "M1")
	_ = f.SetCellStyle(sheet, "A1", "M1", s.title)
	_ = f.SetRowHeight(sheet, 1, 28)

	groups := []string{}
	byGroup := map[string][]compExportRow{}
	for _, row := range data.Rows {
		key := row.Group
		if key == "" {
			key = "(Tanpa Group)"
		}
		if _, ok := byGroup[key]; !ok {
			groups = append(groups, key)
		}
		byGroup[key] = append(byGroup[key], row)
	}

	year := ""
	if data.Period != nil {
		year = strconv.Itoa(data.Period.PeriodYear)
	}

	row := 2
	totalGajiPokok, totalRaw, totalPembulatan, totalPotongan, totalTerima := 0.0, 0.0, 0.0, 0.0, 0.0
	for _, group := range groups {
		label := strings.TrimSpace(group)
		// Nama kelompok versi baru sudah memuat tahun (mis. "KOMPENSASI
		// DESEMBER (1) 2026"); tahun hanya ditambahkan bila belum ada.
		if year != "" && !strings.HasSuffix(label, year) {
			label = strings.TrimSpace(label + " " + year)
		}
		head := []string{"NO", "NAMA", "REKENING", "BANK", "CABANG", label,
			"", "", "", "", "PEMBULATAN", "POTONGAN", "TOTAL TERIMA"}
		for i, value := range head {
			col, _ := excelize.ColumnNumberToName(i + 1)
			_ = f.SetCellStr(sheet, compCell(col, row), value)
		}
		_ = f.MergeCell(sheet, compCell("F", row), compCell("J", row))
		_ = f.SetCellStyle(sheet, compCell("A", row), compCell("M", row), s.sectionHead)
		_ = f.SetCellStyle(sheet, compCell("F", row), compCell("F", row), s.sectionLeft)
		_ = f.SetRowHeight(sheet, row, 22)
		row++

		for i, contract := range byGroup[group] {
			writeCompKompensasiRow(f, s, sheet, row, i+1, contract)
			totalGajiPokok += contract.GajiPokok
			totalRaw += contract.TotalRaw
			totalPembulatan += contract.Pembulatan
			totalPotongan += contract.Potongan
			totalTerima += contract.Terima
			row++
		}
		row++ // baris kosong pemisah antar kelompok
	}

	_ = f.SetCellStr(sheet, compCell("A", row), "TOTAL")
	_ = f.MergeCell(sheet, compCell("A", row), compCell("E", row))
	_ = f.SetCellValue(sheet, compCell("H", row), totalGajiPokok)
	_ = f.SetCellValue(sheet, compCell("J", row), math.Round(totalRaw*100)/100)
	_ = f.SetCellValue(sheet, compCell("K", row), totalPembulatan)
	if totalPotongan > 0 {
		_ = f.SetCellValue(sheet, compCell("L", row), totalPotongan)
	}
	_ = f.SetCellValue(sheet, compCell("M", row), totalTerima)
	_ = f.SetCellStyle(sheet, compCell("A", row), compCell("E", row), s.totalCenter)
	_ = f.SetCellStyle(sheet, compCell("F", row), compCell("G", row), s.totalRight)
	_ = f.SetCellStyle(sheet, compCell("H", row), compCell("M", row), s.totalMoney)
	_ = f.SetRowHeight(sheet, row, 22)

	_ = f.SetPageLayout(sheet, &excelize.PageLayoutOptions{
		Size:        compPtrInt(9),
		Orientation: compPtrStr("landscape"),
		FitToHeight: compPtrInt(1),
		FitToWidth:  compPtrInt(1),
	})
	_ = f.SetPageMargins(sheet, &excelize.PageLayoutMarginsOptions{
		Left:   compPtrFloat(0.3),
		Right:  compPtrFloat(0.3),
		Top:    compPtrFloat(0.5),
		Bottom: compPtrFloat(0.5),
		Header: compPtrFloat(0.3),
		Footer: compPtrFloat(0.3),
	})
}

func writeCompKompensasiRow(f *excelize.File, s *compStyles, sheet string, row, no int, r compExportRow) {
	_ = f.SetCellValue(sheet, compCell("A", row), no)
	setCompStr(f, sheet, compCell("B", row), r.Name)
	_ = f.SetCellStr(sheet, compCell("C", row), compDash(r.Norek))
	_ = f.SetCellStr(sheet, compCell("D", row), compDash(r.BankName))
	_ = f.SetCellStr(sheet, compCell("E", row), compDash(r.Cabang))
	setCompStr(f, sheet, compCell("F", row), r.StartDate)
	setCompStr(f, sheet, compCell("G", row), r.EndDate)
	_ = f.SetCellValue(sheet, compCell("H", row), r.GajiPokok)
	_ = f.SetCellValue(sheet, compCell("I", row), r.Duration)
	_ = f.SetCellValue(sheet, compCell("J", row), r.TotalRaw)
	_ = f.SetCellValue(sheet, compCell("K", row), r.Pembulatan)
	if r.Potongan > 0 {
		_ = f.SetCellValue(sheet, compCell("L", row), r.Potongan)
	}
	_ = f.SetCellValue(sheet, compCell("M", row), r.Terima)

	_ = f.SetCellStyle(sheet, compCell("A", row), compCell("A", row), s.dataCenter)
	_ = f.SetCellStyle(sheet, compCell("B", row), compCell("B", row), s.dataLeft)
	_ = f.SetCellStyle(sheet, compCell("C", row), compCell("C", row), s.dataText)
	_ = f.SetCellStyle(sheet, compCell("D", row), compCell("E", row), s.dataCenter)
	_ = f.SetCellStyle(sheet, compCell("F", row), compCell("G", row), s.dataCenter)
	_ = f.SetCellStyle(sheet, compCell("H", row), compCell("H", row), s.dataMoney)
	_ = f.SetCellStyle(sheet, compCell("I", row), compCell("I", row), s.dataCenterNo)
	_ = f.SetCellStyle(sheet, compCell("J", row), compCell("M", row), s.dataMoney)
}

// ── sheet TRANSFER BANK ───────────────────────────────────────────────────

func writeCompBankSheet(f *excelize.File, s *compStyles, data compWorkbookData) {
	const sheet = "TRANSFER BANK"

	widths := []float64{32, 22, 22, 16, 18, 18, 16}
	for i, width := range widths {
		col, _ := excelize.ColumnNumberToName(i + 1)
		_ = f.SetColWidth(sheet, col, col, width)
	}

	headers := []string{"PENERIMA", "NOREK", "SINGKATAN NAMA BANK", "CABANG", "NOMINAL", "TANGGAL TRANSAKSI", "KETERANGAN"}
	for i, header := range headers {
		col, _ := excelize.ColumnNumberToName(i + 1)
		_ = f.SetCellStr(sheet, compCell(col, 1), header)
	}
	_ = f.SetCellStyle(sheet, "A1", "G1", s.bankHeader)
	_ = f.SetRowHeight(sheet, 1, 24)

	for i, r := range data.Rows {
		row := i + 2
		penerima := strings.TrimSpace(r.AccountName)
		if penerima == "" {
			penerima = r.Name
		}
		setCompStr(f, sheet, compCell("A", row), penerima)
		setCompStr(f, sheet, compCell("B", row), r.Norek)
		setCompStr(f, sheet, compCell("C", row), r.BankName)
		setCompStr(f, sheet, compCell("D", row), r.Cabang)
		_ = f.SetCellValue(sheet, compCell("E", row), r.Terima)
		setCompStr(f, sheet, compCell("F", row), r.PaidAt)
		_ = f.SetCellStr(sheet, compCell("G", row), "KOMPENSASI")

		left, norek, money := s.bankLeft, s.bankNorek, s.bankMoney
		if i%2 == 1 {
			left, norek, money = s.bankLeftAlt, s.bankNorekAlt, s.bankMoneyAlt
		}
		_ = f.SetCellStyle(sheet, compCell("A", row), compCell("A", row), left)
		_ = f.SetCellStyle(sheet, compCell("B", row), compCell("B", row), norek)
		_ = f.SetCellStyle(sheet, compCell("C", row), compCell("D", row), left)
		_ = f.SetCellStyle(sheet, compCell("E", row), compCell("E", row), money)
		_ = f.SetCellStyle(sheet, compCell("F", row), compCell("G", row), left)
		_ = f.SetRowHeight(sheet, row, 20)
	}

	_ = f.SetPanes(sheet, &excelize.Panes{
		Freeze:      true,
		YSplit:      1,
		TopLeftCell: "A2",
		ActivePane:  "bottomLeft",
	})
	_ = f.SetPageLayout(sheet, &excelize.PageLayoutOptions{Size: compPtrInt(1)})
}

// ── sheet RESUME ──────────────────────────────────────────────────────────

type compResumeRow struct {
	position string
	male     int
	female   int
	total    float64
}

func writeCompResumeSheet(f *excelize.File, s *compStyles, data compWorkbookData) {
	const sheet = "RESUME"

	widths := []float64{6, 24, 18, 18, 24}
	for i, width := range widths {
		col, _ := excelize.ColumnNumberToName(i + 1)
		_ = f.SetColWidth(sheet, col, col, width)
	}

	_ = f.SetCellStr(sheet, "A1", "RESUME UANG KOMPENSASI")
	_ = f.MergeCell(sheet, "A1", "E1")
	_ = f.SetCellStyle(sheet, "A1", "E1", s.resTitle)
	_ = f.SetRowHeight(sheet, 1, 26)

	_ = f.SetCellStr(sheet, "A2", data.CompanyName)
	_ = f.MergeCell(sheet, "A2", "E2")
	_ = f.SetCellStyle(sheet, "A2", "E2", s.resCompany)

	year, month := 0, ""
	if data.Period != nil {
		year = data.Period.PeriodYear
		month = compMonthName(data.Period.PeriodMonth)
	}
	_ = f.SetCellValue(sheet, "A3", year)
	_ = f.MergeCell(sheet, "A3", "E3")
	_ = f.SetCellStyle(sheet, "A3", "E3", s.resYear)

	_ = f.SetCellStr(sheet, "A4", month)
	_ = f.MergeCell(sheet, "A4", "E4")
	_ = f.SetCellStyle(sheet, "A4", "E4", s.resMonth)

	headers := []string{"NO", "POSISI", "TOTAL KARYAWAN (L)", "TOTAL KARYAWAN (P)", "TOTAL KOMPENSASI"}
	for i, header := range headers {
		col, _ := excelize.ColumnNumberToName(i + 1)
		_ = f.SetCellStr(sheet, compCell(col, 6), header)
	}
	_ = f.SetCellStyle(sheet, "A6", "E6", s.resHeader)
	_ = f.SetRowHeight(sheet, 6, 30)

	rows, total, totalPotongan := compResumeRows(data.Rows)

	row := 7
	totalMale, totalFemale := 0, 0
	totalKompensasi := 0.0
	for i, r := range rows {
		_ = f.SetCellValue(sheet, compCell("A", row), i+1)
		_ = f.SetCellStr(sheet, compCell("B", row), r.position)
		_ = f.SetCellValue(sheet, compCell("C", row), r.male)
		_ = f.SetCellValue(sheet, compCell("D", row), r.female)
		_ = f.SetCellValue(sheet, compCell("E", row), r.total)
		_ = f.SetCellStyle(sheet, compCell("A", row), compCell("A", row), s.resCenter)
		_ = f.SetCellStyle(sheet, compCell("B", row), compCell("B", row), s.resLeft)
		_ = f.SetCellStyle(sheet, compCell("C", row), compCell("D", row), s.resCenter)
		_ = f.SetCellStyle(sheet, compCell("E", row), compCell("E", row), s.resMoney)
		totalMale += r.male
		totalFemale += r.female
		totalKompensasi += r.total
		row++
	}

	_ = f.SetCellStr(sheet, compCell("A", row), "TOTAL")
	_ = f.MergeCell(sheet, compCell("A", row), compCell("B", row))
	_ = f.SetCellValue(sheet, compCell("C", row), totalMale)
	_ = f.SetCellValue(sheet, compCell("D", row), totalFemale)
	_ = f.SetCellValue(sheet, compCell("E", row), totalKompensasi)
	_ = f.SetCellStyle(sheet, compCell("A", row), compCell("A", row), s.resTotalRight)
	_ = f.SetCellStyle(sheet, compCell("B", row), compCell("B", row), s.resTotalCenter)
	_ = f.SetCellStyle(sheet, compCell("C", row), compCell("D", row), s.resTotalCenter)
	_ = f.SetCellStyle(sheet, compCell("E", row), compCell("E", row), s.resTotalMoney)

	// Ringkasan pembayaran: tiga baris kosong setelah baris TOTAL.
	summaryRow := row + 3
	_ = f.SetCellStr(sheet, compCell("A", summaryRow), "Ringkasan Pembayaran / Rekapitulasi:")
	_ = f.SetCellStyle(sheet, compCell("A", summaryRow), compCell("A", summaryRow), s.summaryTitle)
	summaryRow++

	pembayaran := total
	sisa := 0.0
	lines := []struct {
		label string
		value float64
	}{
		{"Total Kompensasi:", total},
		{"Potongan Admin:", totalPotongan},
		{"Pembayaran / Penyesuaian:", pembayaran},
		{"Sisa:", sisa},
	}
	for _, line := range lines {
		_ = f.SetCellStr(sheet, compCell("A", summaryRow), line.label)
		_ = f.SetCellValue(sheet, compCell("E", summaryRow), line.value)
		_ = f.SetCellStyle(sheet, compCell("A", summaryRow), compCell("A", summaryRow), s.summaryLabel)
		_ = f.SetCellStyle(sheet, compCell("E", summaryRow), compCell("E", summaryRow), s.summaryMoney)
		summaryRow++
	}

	_ = f.SetPageLayout(sheet, &excelize.PageLayoutOptions{Size: compPtrInt(1)})
}

// compResumeRows mengagregasi kontrak per posisi, dipisah gender L/P.
func compResumeRows(rows []compExportRow) ([]compResumeRow, float64, float64) {
	order := []string{}
	byPosition := map[string]*compResumeRow{}
	tanpaPosisi := (*compResumeRow)(nil)

	for _, r := range rows {
		if r.Gender != "L" && r.Gender != "P" {
			continue
		}
		key := strings.TrimSpace(r.Position)
		var agg *compResumeRow
		if key == "" {
			if tanpaPosisi == nil {
				tanpaPosisi = &compResumeRow{position: "TANPA POSISI"}
			}
			agg = tanpaPosisi
		} else {
			if byPosition[key] == nil {
				byPosition[key] = &compResumeRow{position: key}
				order = append(order, key)
			}
			agg = byPosition[key]
		}
		if r.Gender == "L" {
			agg.male++
		} else {
			agg.female++
		}
		agg.total += r.Terima
	}

	out := make([]compResumeRow, 0, len(order)+1)
	total, totalPotongan := 0.0, 0.0
	for _, key := range order {
		agg := byPosition[key]
		out = append(out, *agg)
		total += agg.total
	}
	if tanpaPosisi != nil {
		out = append(out, *tanpaPosisi)
		total += tanpaPosisi.total
	}
	return out, total, totalPotongan
}

func compMonthName(month int) string {
	names := []string{"JANUARI", "FEBRUARI", "MARET", "APRIL", "MEI", "JUNI",
		"JULI", "AGUSTUS", "SEPTEMBER", "OKTOBER", "NOVEMBER", "DESEMBER"}
	if month < 1 || month > 12 {
		return ""
	}
	return names[month-1]
}
