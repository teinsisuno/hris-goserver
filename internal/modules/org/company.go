package org

import (
	"database/sql"
	"net/http"
	"regexp"
	"strings"

	"hris/internal/httpx"
)

type companyRow struct {
	ID        int64          `gorm:"column:id"`
	UUID      sql.NullString `gorm:"column:uuid"`
	Name      string         `gorm:"column:name"`
	LogoPath  sql.NullString `gorm:"column:logo_path"`
	NPWP      sql.NullString `gorm:"column:npwp"`
	Address   sql.NullString `gorm:"column:address"`
	Phone     sql.NullString `gorm:"column:phone"`
	Email     sql.NullString `gorm:"column:email"`
	Website   sql.NullString `gorm:"column:website"`
	CreatedAt sql.NullTime   `gorm:"column:created_at"`
	UpdatedAt sql.NullTime   `gorm:"column:updated_at"`
	DeletedAt sql.NullTime   `gorm:"column:deleted_at"`
}

type branchRow struct {
	ID        int64          `gorm:"column:id"`
	UUID      sql.NullString `gorm:"column:uuid"`
	CompanyID int64          `gorm:"column:company_id"`
	Name      string         `gorm:"column:name"`
	Code      sql.NullString `gorm:"column:code"`
	Address   sql.NullString `gorm:"column:address"`
	Phone     sql.NullString `gorm:"column:phone"`
	Email     sql.NullString `gorm:"column:email"`
	PicName   sql.NullString `gorm:"column:pic_name"`
	HrName    sql.NullString `gorm:"column:hr_name"`
	PicTtd    sql.NullString `gorm:"column:pic_ttd"`
	CreatedAt sql.NullTime   `gorm:"column:created_at"`
	UpdatedAt sql.NullTime   `gorm:"column:updated_at"`
	DeletedAt sql.NullTime   `gorm:"column:deleted_at"`
}

func (r companyRow) mapValue() httpx.H {
	return httpx.H{
		"id":         r.ID,
		"uuid":       ns(r.UUID),
		"name":       r.Name,
		"logo_path":  ns(r.LogoPath),
		"npwp":       ns(r.NPWP),
		"address":    ns(r.Address),
		"phone":      ns(r.Phone),
		"email":      ns(r.Email),
		"website":    ns(r.Website),
		"created_at": nts(r.CreatedAt),
		"updated_at": nts(r.UpdatedAt),
		"deleted_at": nts(r.DeletedAt),
	}
}

func (r branchRow) mapValue() httpx.H {
	return httpx.H{
		"id":         r.ID,
		"uuid":       ns(r.UUID),
		"company_id": r.CompanyID,
		"name":       r.Name,
		"code":       ns(r.Code),
		"address":    ns(r.Address),
		"phone":      ns(r.Phone),
		"email":      ns(r.Email),
		"pic_name":   ns(r.PicName),
		"hr_name":    ns(r.HrName),
		"pic_ttd":    ns(r.PicTtd),
		"created_at": nts(r.CreatedAt),
		"updated_at": nts(r.UpdatedAt),
		"deleted_at": nts(r.DeletedAt),
	}
}

func (h *handler) companyProfileShow(w http.ResponseWriter, _ *http.Request) {
	var company companyRow
	err := h.deps.DB.Table("companies").Where("deleted_at IS NULL").Order("id").Take(&company).Error
	if err != nil {
		httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{"company": nil, "branch": nil}})
		return
	}
	var branches []branchRow
	h.deps.DB.Table("branches").Where("company_id = ? AND deleted_at IS NULL", company.ID).Order("id").Find(&branches)

	cm := company.mapValue()
	list := make([]any, 0, len(branches))
	for _, b := range branches {
		list = append(list, b.mapValue())
	}
	cm["branches"] = list

	var branch any
	if len(branches) > 0 {
		branch = branches[0].mapValue()
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{"company": cm, "branch": branch}})
}

func (h *handler) companyProfileUpdate(w http.ResponseWriter, r *http.Request) {
	values := map[string]string{}
	present := map[string]bool{}
	var logoFile, ttdFile string
	var logoFound, ttdFound bool
	var logoErr, ttdErr error

	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			httpx.Err(w, http.StatusBadRequest, "Form data tidak valid.")
			return
		}
		for k, vs := range r.MultipartForm.Value {
			present[k] = true
			if len(vs) > 0 {
				values[k] = vs[0]
			}
		}
		logoFile, logoFound, logoErr = saveUpload(r, "logo", h.deps.Cfg.StorageDir, "logos", imageTypes, 2048*1024)
		ttdFile, ttdFound, ttdErr = saveUpload(r, "branch_pic_ttd", h.deps.Cfg.StorageDir, "ttd", signTypes, 2048*1024)
	} else {
		body, err := decodeBody(r)
		if err != nil {
			httpx.Err(w, http.StatusBadRequest, "Body permintaan tidak valid.")
			return
		}
		for k := range body {
			present[k] = true
		}
		for _, k := range []string{
			"company_name", "company_npwp", "company_address", "company_phone",
			"company_email", "company_website", "branch_name", "branch_code",
			"branch_address", "branch_phone", "branch_email", "branch_pic_name",
			"branch_hr_name", "remove_pic_ttd",
		} {
			if v, ok := strVal(body, k); ok {
				values[k] = v
			}
		}
	}

	v := newValidation()
	companyName := values["company_name"]
	branchName := values["branch_name"]
	if strings.TrimSpace(companyName) == "" {
		v.add("company_name", "Nama perusahaan wajib diisi.")
	} else if len(companyName) > 255 {
		v.add("company_name", "Nama perusahaan terlalu panjang.")
	}
	if strings.TrimSpace(branchName) == "" {
		v.add("branch_name", "Nama cabang wajib diisi.")
	} else if len(branchName) > 255 {
		v.add("branch_name", "Nama cabang terlalu panjang.")
	}
	if values["company_npwp"] != "" && len(values["company_npwp"]) > 255 {
		v.add("company_npwp", "NPWP terlalu panjang.")
	}
	if values["company_phone"] != "" && len(values["company_phone"]) > 50 {
		v.add("company_phone", "Telepon terlalu panjang.")
	}
	if values["company_email"] != "" && !validEmail(values["company_email"]) {
		v.add("company_email", "Format email perusahaan tidak valid.")
	}
	if values["branch_phone"] != "" && len(values["branch_phone"]) > 50 {
		v.add("branch_phone", "Telepon cabang terlalu panjang.")
	}
	if values["branch_email"] != "" && !validEmail(values["branch_email"]) {
		v.add("branch_email", "Format email cabang tidak valid.")
	}
	if values["branch_code"] != "" && len(values["branch_code"]) > 50 {
		v.add("branch_code", "Kode cabang terlalu panjang.")
	}
	if values["branch_pic_name"] != "" && len(values["branch_pic_name"]) > 255 {
		v.add("branch_pic_name", "Nama PIC terlalu panjang.")
	}
	if values["branch_hr_name"] != "" && len(values["branch_hr_name"]) > 255 {
		v.add("branch_hr_name", "Nama HR terlalu panjang.")
	}
	if logoErr != nil {
		if logoErr.Error() == "too large" {
			v.add("logo", "Logo maksimal 2 MB.")
		} else {
			v.add("logo", "Logo harus berupa gambar JPG, PNG, atau GIF.")
		}
	}
	if ttdErr != nil {
		if ttdErr.Error() == "too large" {
			v.add("branch_pic_ttd", "Tanda tangan maksimal 2 MB.")
		} else {
			v.add("branch_pic_ttd", "Tanda tangan harus berupa gambar JPG atau PNG.")
		}
	}
	if !v.empty() {
		v.respond(w)
		return
	}

	var company companyRow
	err := h.deps.DB.Table("companies").Where("deleted_at IS NULL").Order("id").Take(&company).Error
	c := now()
	if err != nil {
		companyData := map[string]any{
			"name":       companyName,
			"npwp":       valueOrNil(values, present, "company_npwp"),
			"address":    valueOrNil(values, present, "company_address"),
			"phone":      valueOrNil(values, present, "company_phone"),
			"email":      valueOrNil(values, present, "company_email"),
			"website":    valueOrNil(values, present, "company_website"),
			"created_at": c,
			"updated_at": c,
		}
		if err := h.deps.DB.Table("companies").Create(companyData).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan profil perusahaan.")
			return
		}
		h.deps.DB.Table("companies").Order("id DESC").Take(&company)
	} else {
		updates := map[string]any{
			"name":       companyName,
			"npwp":       valueOrNil(values, present, "company_npwp"),
			"address":    valueOrNil(values, present, "company_address"),
			"phone":      valueOrNil(values, present, "company_phone"),
			"email":      valueOrNil(values, present, "company_email"),
			"website":    valueOrNil(values, present, "company_website"),
			"updated_at": c,
		}
		if logoFound {
			deleteStored(h.deps.Cfg.StorageDir, company.LogoPath.String)
			updates["logo_path"] = logoFile
		}
		if err := h.deps.DB.Table("companies").Where("id = ?", company.ID).Updates(updates).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan profil perusahaan.")
			return
		}
	}

	var branch branchRow
	berr := h.deps.DB.Table("branches").Where("company_id = ? AND deleted_at IS NULL", company.ID).Order("id").Take(&branch).Error
	if berr != nil {
		branchData := map[string]any{
			"company_id": company.ID,
			"name":       branchName,
			"code":       valueOrNil(values, present, "branch_code"),
			"address":    valueOrNil(values, present, "branch_address"),
			"phone":      valueOrNil(values, present, "branch_phone"),
			"email":      valueOrNil(values, present, "branch_email"),
			"pic_name":   valueOrNil(values, present, "branch_pic_name"),
			"hr_name":    valueOrNil(values, present, "branch_hr_name"),
			"created_at": c,
			"updated_at": c,
		}
		if ttdFound {
			branchData["pic_ttd"] = ttdFile
		}
		if err := h.deps.DB.Table("branches").Create(branchData).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan profil cabang.")
			return
		}
	} else {
		updates := map[string]any{
			"name":       branchName,
			"code":       valueOrNil(values, present, "branch_code"),
			"address":    valueOrNil(values, present, "branch_address"),
			"phone":      valueOrNil(values, present, "branch_phone"),
			"email":      valueOrNil(values, present, "branch_email"),
			"pic_name":   valueOrNil(values, present, "branch_pic_name"),
			"hr_name":    valueOrNil(values, present, "branch_hr_name"),
			"updated_at": c,
		}
		if ttdFound {
			deleteStored(h.deps.Cfg.StorageDir, branch.PicTtd.String)
			updates["pic_ttd"] = ttdFile
		} else if removeFlag(values, present, "remove_pic_ttd") {
			deleteStored(h.deps.Cfg.StorageDir, branch.PicTtd.String)
			updates["pic_ttd"] = nil
		}
		if err := h.deps.DB.Table("branches").Where("id = ?", branch.ID).Updates(updates).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan profil cabang.")
			return
		}
	}

	var freshCompany companyRow
	h.deps.DB.Table("companies").Where("id = ?", company.ID).Take(&freshCompany)
	var freshBranch branchRow
	h.deps.DB.Table("branches").Where("company_id = ? AND deleted_at IS NULL", company.ID).Order("id").Take(&freshBranch)
	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Profil Perusahaan berhasil disimpan",
		"data": httpx.H{
			"company": freshCompany.mapValue(),
			"branch":  freshBranch.mapValue(),
		},
	})
}

var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

func validEmail(s string) bool { return emailRe.MatchString(s) }

func valueOrNil(values map[string]string, present map[string]bool, key string) any {
	if !present[key] {
		return nil
	}
	return values[key]
}

func removeFlag(values map[string]string, present map[string]bool, key string) bool {
	if !present[key] {
		return false
	}
	v := values[key]
	return v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "on")
}
