package reports

import (
	"net/http"

	"hris/internal/httpx"
)

func (h *handler) lemburUangMakanOptions(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan lembur & uang makan")
	if !ok {
		return
	}
	out := h.svc.options(f.Period, f.WorkBaseID)
	httpx.JSON(w, http.StatusOK, out)
}

func (h *handler) lemburUangMakanDetail(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan lembur & uang makan")
	if !ok {
		return
	}
	out := h.svc.detail(f.Period, f.WorkBaseID, f.GroupCodes, f.OnlyWithData)
	out["work_base"] = h.workBasePayload(f.WorkBase)
	httpx.JSON(w, http.StatusOK, out)
}

func (h *handler) lemburUangMakanResume(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan lembur & uang makan")
	if !ok {
		return
	}
	out := h.svc.resume(f.Period, f.WorkBaseID, f.GroupCodes, f.OnlyWithData)
	out["work_base"] = h.workBasePayload(f.WorkBase)
	httpx.JSON(w, http.StatusOK, out)
}

func (h *handler) exportLemburUangMakanDetail(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan lembur & uang makan")
	if !ok {
		return
	}
	out := h.svc.detail(f.Period, f.WorkBaseID, f.GroupCodes, f.OnlyWithData)
	sections, _ := out["sections"].([]httpx.H)
	if len(sections) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data untuk diekspor pada periode & buku ini.")
		return
	}
	dates, _ := out["dates"].([]string)
	filename := "Rincian_Lembur_Uang_Makan_" + f.WorkBase.Code + "_" + safeFile(f.Period.Name) + ".xlsx"
	h.writeDetailWorkbook(w, sections, dates, f.Period.Name, f.WorkBase.Name, filename)
}

func (h *handler) exportLemburUangMakanResume(w http.ResponseWriter, r *http.Request) {
	f, ok := h.parseFilters(w, r, "laporan lembur & uang makan")
	if !ok {
		return
	}
	out := h.svc.resume(f.Period, f.WorkBaseID, f.GroupCodes, f.OnlyWithData)
	sections, _ := out["sections"].([]httpx.H)
	if len(sections) == 0 {
		httpx.Err(w, http.StatusUnprocessableEntity, "Tidak ada data untuk diekspor pada periode & buku ini.")
		return
	}
	dates, _ := out["dates"].([]string)
	filename := "Resume_Lembur_Uang_Makan_" + f.WorkBase.Code + "_" + safeFile(f.Period.Name) + ".xlsx"
	h.writeResumeWorkbook(w, sections, dates, f.Period.Name, f.WorkBase.Name, filename)
}
