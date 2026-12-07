package nonemployee

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"hris/internal/httpx"
	payrollread "hris/internal/modules/payroll/readservice"
)

// ─── Rekap per masa ───────────────────────────────────────────────────────

func (h *handler) pphRecapExport(w http.ResponseWriter, r *http.Request) {
	periodID := queryInt64(r, "period_id")
	workBaseID := queryInt64(r, "work_base_id")
	if periodID <= 0 || workBaseID <= 0 {
		fields := map[string][]string{}
		if periodID <= 0 {
			fields["period_id"] = []string{"Masa payroll wajib dipilih."}
		}
		if workBaseID <= 0 {
			fields["work_base_id"] = []string{"Work base wajib dipilih."}
		}
		httpx.Validation(w, fields)
		return
	}
	period, ok := payrollread.LoadPeriod(h.deps.DB, periodID)
	if !ok {
		httpx.Validation(w, map[string][]string{"period_id": {"Periode payroll tidak ditemukan."}})
		return
	}
	wb, ok := payrollread.LoadWorkBase(h.deps.DB, workBaseID)
	if !ok {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan."}})
		return
	}
	active, err := workBaseActive(h.deps.DB, workBaseID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa work base.")
		return
	}
	if !active {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan atau tidak aktif."}})
		return
	}

	filters := recapFilters{
		PeriodID:   periodID,
		WorkBaseID: workBaseID,
		Category:   strings.TrimSpace(r.URL.Query().Get("category")),
		Search:     strings.TrimSpace(r.URL.Query().Get("search")),
	}
	rows, err := h.recapRows(filters)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat rekap PPh.")
		return
	}
	if len(rows) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Tidak ada non karyawan pada buku ini untuk diekspor.")
		return
	}

	f, st := newXL()
	sheet := "Rekap PPh Non Karyawan"
	_ = f.SetSheetName("Sheet1", sheet)

	const lastCol = 18
	mergeTitle(f, sheet, 1, lastCol, "REKAP PPh 21 NON KARYAWAN", st.title)
	subtitle := fmt.Sprintf("%s · %s · %s", period.Name, wb.Code+" "+wb.Name, "Pencatatan & pemotongan per masa")
	mergeTitle(f, sheet, 2, lastCol, subtitle, st.sub)
	_ = f.SetRowHeight(sheet, 1, 24)

	headers := []string{
		"No", "Kode", "Nama", "Kategori", "NIK", "NPWP", "PTKP", "Metode",
		"Bruto", "DPP", "Tarif (%)", "PPh", "DTP", "Dipotong", "Netto",
		"Status", "Tgl Bayar", "No. Referensi",
	}
	for i, title := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 4)
		setCell(f, sheet, cell, title, st.header)
	}
	_ = f.SetRowHeight(sheet, 4, 30)

	totalCols := map[int]float64{}
	type catRow struct {
		label              string
		count              int
		gross, pph, deduct float64
	}
	catOrder := []string{}
	catMap := map[string]*catRow{}

	for index, row := range rows {
		line := index + 5
		value := row.mapValue()
		cells := []any{
			index + 1, row.Code, row.Name, categoryLabel(row.Category),
			value["nik"], value["npwp"], value["ptkp_status"], value["calc_method_label"],
			value["gross_income"], value["dpp"], value["tax_rate"], value["pph_amount"],
			dtpAmount(row), value["pph_deducted"], value["net_income"],
			statusLabel(row), value["payment_date"], value["reference_no"],
		}
		for i, v := range cells {
			cell, _ := excelize.CoordinatesToCellName(i+1, line)
			switch i + 1 {
			case 1, 5, 6, 7, 16, 17:
				setCell(f, sheet, cell, v, st.center)
			case 9, 10, 12, 13, 14, 15:
				setCell(f, sheet, cell, v, st.money)
			case 11:
				setCell(f, sheet, cell, v, st.percent)
			default:
				setCell(f, sheet, cell, v, st.text)
			}
		}
		totalCols[9] += nf(row.GrossIncome)
		totalCols[10] += nf(row.DPP)
		totalCols[12] += nf(row.PPhAmount)
		totalCols[13] += dtpAmount(row)
		totalCols[14] += nf(row.PPhDeducted)
		totalCols[15] += nf(row.NetIncome)

		if _, seen := catMap[row.Category]; !seen {
			catMap[row.Category] = &catRow{label: categoryLabel(row.Category)}
			catOrder = append(catOrder, row.Category)
		}
		cat := catMap[row.Category]
		if row.IncomeID.Valid {
			cat.count++
			cat.gross += nf(row.GrossIncome)
			cat.pph += nf(row.PPhAmount)
			cat.deduct += nf(row.PPhDeducted)
		}
	}

	totalLine := len(rows) + 5
	_ = f.MergeCell(sheet, fmt.Sprintf("A%d", totalLine), fmt.Sprintf("H%d", totalLine))
	setCell(f, sheet, fmt.Sprintf("A%d", totalLine), "TOTAL", st.totalText)
	for col := 9; col <= 15; col++ {
		cell, _ := excelize.CoordinatesToCellName(col, totalLine)
		if col == 11 { // Tarif (%) tidak dijumlahkan
			setCell(f, sheet, cell, "", st.totalText)
			continue
		}
		setCell(f, sheet, cell, round2(totalCols[col]), st.totalMoney)
	}
	for col := 16; col <= lastCol; col++ {
		cell, _ := excelize.CoordinatesToCellName(col, totalLine)
		setCell(f, sheet, cell, "", st.totalText)
	}
	_ = f.SetRowHeight(sheet, totalLine, 20)

	// Subtotal per kategori.
	start := totalLine + 3
	mergeTitle(f, sheet, start-1, 8, "SUBTOTAL PER KATEGORI", st.sub)
	catHeaders := []string{"Kategori", "Jumlah Penerima", "Bruto", "PPh", "Dipotong"}
	for i, title := range catHeaders {
		cell, _ := excelize.CoordinatesToCellName(i+1, start)
		setCell(f, sheet, cell, title, st.header)
	}
	for i, key := range catOrder {
		cat := catMap[key]
		line := start + 1 + i
		setCell(f, sheet, fmt.Sprintf("A%d", line), cat.label, st.text)
		setCell(f, sheet, fmt.Sprintf("B%d", line), cat.count, st.center)
		setCell(f, sheet, fmt.Sprintf("C%d", line), round2(cat.gross), st.money)
		setCell(f, sheet, fmt.Sprintf("D%d", line), round2(cat.pph), st.money)
		setCell(f, sheet, fmt.Sprintf("E%d", line), round2(cat.deduct), st.money)
	}

	_ = f.SetColWidth(sheet, "A", "A", 5)
	_ = f.SetColWidth(sheet, "B", "B", 11)
	_ = f.SetColWidth(sheet, "C", "C", 26)
	_ = f.SetColWidth(sheet, "D", "D", 20)
	_ = f.SetColWidth(sheet, "E", "G", 18)
	_ = f.SetColWidth(sheet, "H", "H", 26)
	_ = f.SetColWidth(sheet, "I", "O", 14)
	_ = f.SetColWidth(sheet, "P", "P", 14)
	_ = f.SetColWidth(sheet, "Q", "R", 16)
	freezeXL(f, sheet, "C5")

	filename := "Rekap_PPh_Non_Karyawan_" + safeFile(period.Name) + ".xlsx"
	sendXLSX(w, f, filename)
}

// ─── Laporan tahunan ──────────────────────────────────────────────────────

func (h *handler) pphAnnualExport(w http.ResponseWriter, r *http.Request) {
	year := int(queryInt64(r, "year"))
	workBaseID := queryInt64(r, "work_base_id")
	fields := map[string][]string{}
	if year < 2000 || year > 2100 {
		fields["year"] = []string{"Tahun wajib diisi antara 2000 dan 2100."}
	}
	if workBaseID <= 0 {
		fields["work_base_id"] = []string{"Work base wajib dipilih."}
	}
	if len(fields) > 0 {
		httpx.Validation(w, fields)
		return
	}
	wb, ok := payrollread.LoadWorkBase(h.deps.DB, workBaseID)
	if !ok {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan."}})
		return
	}
	active, err := workBaseActive(h.deps.DB, workBaseID)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memeriksa work base.")
		return
	}
	if !active {
		httpx.Validation(w, map[string][]string{"work_base_id": {"Work base tidak ditemukan atau tidak aktif."}})
		return
	}

	search := strings.TrimSpace(r.URL.Query().Get("search"))
	records, err := NewReadService(h.deps.DB).ReportRows(workBaseID, year)
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal memuat laporan tahunan.")
		return
	}
	records = filterRecords(records, search)
	if len(records) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity,
			"Tidak ada data PPh non karyawan untuk tahun & buku ini.")
		return
	}
	matrix := buildAnnualMatrix(records)

	f, st := newXL()
	sheet := "Laporan PPh Non Karyawan"
	_ = f.SetSheetName("Sheet1", sheet)

	lastCol := 6 + 12 + 2 // No..PTKP + 12 bulan + 2 total
	mergeTitle(f, sheet, 1, lastCol, "LAPORAN TAHUNAN PPh 21 NON KARYAWAN", st.title)
	mergeTitle(f, sheet, 2, lastCol,
		fmt.Sprintf("Tahun %d · %s · %s", year, wb.Code+" "+wb.Name, "Penerima: freelance, intern, komisaris"),
		st.sub)
	_ = f.SetRowHeight(sheet, 1, 24)

	headers := []string{"No", "Kode", "Nama", "Kategori", "NPWP", "PTKP"}
	headers = append(headers, monthNames...)
	headers = append(headers, "Total PPh", "Total Bruto")
	for i, title := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 4)
		setCell(f, sheet, cell, title, st.header)
	}
	_ = f.SetRowHeight(sheet, 4, 30)

	monthSums := make([]float64, 13)
	totalPPh, totalBruto := 0.0, 0.0
	for index, row := range matrix.Rows {
		line := index + 5
		monthly := row["monthly_pph"].(map[string]any)
		cells := []any{
			index + 1, row["code"], row["name"], row["category_label"], row["npwp"], row["ptkp_status"],
		}
		for month := 1; month <= 12; month++ {
			cellValue := monthly[strconv.Itoa(month)].(httpx.H)
			if has, _ := cellValue["has_data"].(bool); has {
				amount, _ := cellValue["pph_amount"].(float64)
				monthSums[month] += amount
				cells = append(cells, amount)
			} else {
				cells = append(cells, "")
			}
		}
		rowPPh, _ := row["total_pph_report"].(float64)
		rowBruto, _ := row["total_bruto"].(float64)
		totalPPh += rowPPh
		totalBruto += rowBruto
		cells = append(cells, rowPPh, rowBruto)

		for i, v := range cells {
			cell, _ := excelize.CoordinatesToCellName(i+1, line)
			switch {
			case i+1 <= 2:
				setCell(f, sheet, cell, v, st.center)
			case i+1 == 4 || i+1 == 6:
				setCell(f, sheet, cell, v, st.text)
			default:
				setCell(f, sheet, cell, v, st.money)
			}
		}
	}

	totalLine := len(matrix.Rows) + 5
	_ = f.MergeCell(sheet, fmt.Sprintf("A%d", totalLine), fmt.Sprintf("F%d", totalLine))
	setCell(f, sheet, fmt.Sprintf("A%d", totalLine), "TOTAL", st.totalText)
	for month := 1; month <= 12; month++ {
		cell, _ := excelize.CoordinatesToCellName(6+month, totalLine)
		setCell(f, sheet, cell, round2(monthSums[month]), st.totalMoney)
	}
	setCell(f, sheet, fmt.Sprintf("%s%d", mustColumn(19), totalLine), round2(totalPPh), st.totalMoney)
	setCell(f, sheet, fmt.Sprintf("%s%d", mustColumn(20), totalLine), round2(totalBruto), st.totalMoney)

	// Subtotal per kategori.
	start := totalLine + 3
	mergeTitle(f, sheet, start-1, 8, "SUBTOTAL PER KATEGORI", st.sub)
	catHeaders := []string{"Kategori", "Jumlah Penerima", "Bruto", "PPh", "Dipotong"}
	for i, title := range catHeaders {
		cell, _ := excelize.CoordinatesToCellName(i+1, start)
		setCell(f, sheet, cell, title, st.header)
	}
	for i, item := range matrix.ByCategory {
		line := start + 1 + i
		setCell(f, sheet, fmt.Sprintf("A%d", line), item["label"], st.text)
		setCell(f, sheet, fmt.Sprintf("B%d", line), item["count"], st.center)
		setCell(f, sheet, fmt.Sprintf("C%d", line), item["gross_income"], st.money)
		setCell(f, sheet, fmt.Sprintf("D%d", line), item["pph_amount"], st.money)
		setCell(f, sheet, fmt.Sprintf("E%d", line), item["pph_deducted"], st.money)
	}

	_ = f.SetColWidth(sheet, "A", "A", 5)
	_ = f.SetColWidth(sheet, "B", "B", 11)
	_ = f.SetColWidth(sheet, "C", "C", 26)
	_ = f.SetColWidth(sheet, "D", "D", 20)
	_ = f.SetColWidth(sheet, "E", "E", 18)
	_ = f.SetColWidth(sheet, "F", "F", 8)
	_ = f.SetColWidth(sheet, "G", "R", 11)
	_ = f.SetColWidth(sheet, "S", "T", 14)
	freezeXL(f, sheet, "C5")

	sendXLSX(w, f, fmt.Sprintf("Laporan_PPh_Non_Karyawan_%d.xlsx", year))
}

func dtpAmount(row recapRow) float64 {
	if ni(row.IsDTP) != 0 {
		return nf(row.PPhAmount)
	}
	return 0
}

func statusLabel(row recapRow) string {
	if !row.IncomeID.Valid {
		return "Belum dicatat"
	}
	return "Tercatat"
}

func mustColumn(n int) string {
	name, _ := excelize.ColumnNumberToName(n)
	return name
}
