package misc

import (
	"database/sql"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"hris/internal/auth"
	"hris/internal/httpx"
)

type instanceRow struct {
	ID         int64          `gorm:"column:id"`
	Code       string         `gorm:"column:code"`
	Name       string         `gorm:"column:name"`
	BranchName sql.NullString `gorm:"column:branch_name"`
	Slug       string         `gorm:"column:slug"`
	Email      sql.NullString `gorm:"column:email"`
	Phone      sql.NullString `gorm:"column:phone"`
	Address    sql.NullString `gorm:"column:address"`
	Password   sql.NullString `gorm:"column:password"`
}

func (h *handler) instanceStore(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name           string  `json:"name"`
		BranchName     *string `json:"branch_name"`
		Email          string  `json:"email"`
		Phone          *string `json:"phone"`
		Address        *string `json:"address"`
		ResetPassword  *bool   `json:"reset_password"`
		RegeneratePass *bool   `json:"regenerate_password"`
	}
	if herr := decodeJSON(r, &req); herr != nil {
		herr.write(w)
		return
	}
	fields := map[string][]string{}
	if strings.TrimSpace(req.Name) == "" {
		fields["name"] = []string{"The name field is required."}
	} else if len([]rune(req.Name)) > 255 {
		fields["name"] = []string{"The name may not be greater than 255 characters."}
	}
	if strings.TrimSpace(req.Email) == "" {
		fields["email"] = []string{"The email field is required."}
	} else if !strings.Contains(req.Email, "@") || len(req.Email) > 255 {
		fields["email"] = []string{"The email must be a valid email address."}
	}
	if req.BranchName != nil && len([]rune(*req.BranchName)) > 255 {
		fields["branch_name"] = []string{"The branch name may not be greater than 255 characters."}
	}
	if req.Phone != nil && len(*req.Phone) > 50 {
		fields["phone"] = []string{"The phone may not be greater than 50 characters."}
	}
	if req.Address != nil && len(*req.Address) > 1000 {
		fields["address"] = []string{"The address may not be greater than 1000 characters."}
	}
	if len(fields) > 0 {
		httpx.Validation(w, fields)
		return
	}

	resetRequested := boolVal(req.ResetPassword, false) || boolVal(req.RegeneratePass, false)

	var existing instanceRow
	err := h.deps.DB.Table("instances").
		Select("id, code, name, branch_name, slug, email, phone, address, password").
		Where("email = ? AND deleted_at IS NULL", req.Email).Take(&existing).Error

	// A new password is only generated on creation or on an explicit reset.
	newPassword := ""
	if resetRequested || err != nil {
		newPassword = randomUpper(6)
	}

	if err == nil {
		updates := map[string]any{
			"name":       req.Name,
			"updated_at": time.Now(),
		}
		if req.BranchName != nil {
			updates["branch_name"] = *req.BranchName
		}
		if req.Phone != nil {
			updates["phone"] = *req.Phone
		}
		if req.Address != nil {
			updates["address"] = *req.Address
		}
		if newPassword != "" {
			hash, herr := hashPassword(newPassword)
			if herr != nil {
				herr.write(w)
				return
			}
			updates["password"] = hash
		}
		if err := h.deps.DB.Table("instances").Where("id = ?", existing.ID).Updates(updates).Error; err != nil {
			httpx.Err(w, http.StatusInternalServerError, "Instance gagal disimpan.")
			return
		}
		// Code is immutable: keep the stored value, never regenerate it.
		respPassword := any(nil)
		if newPassword != "" {
			respPassword = newPassword
		}
		httpx.JSON(w, http.StatusOK, httpx.H{
			"message": "Instance berhasil disimpan.",
			"data": httpx.H{
				"code":           existing.Code,
				"name":           req.Name,
				"branch_name":    preferString(req.BranchName, existing.BranchName),
				"password":       respPassword,
				"password_reset": newPassword != "",
			},
		})
		return
	}

	code, herr := h.generateInstanceCode()
	if herr != nil {
		herr.write(w)
		return
	}
	hash, herr := hashPassword(newPassword)
	if herr != nil {
		herr.write(w)
		return
	}
	branchName := any(nil)
	if req.BranchName != nil {
		branchName = *req.BranchName
	}
	phone := any(nil)
	if req.Phone != nil {
		phone = *req.Phone
	}
	address := any(nil)
	if req.Address != nil {
		address = *req.Address
	}
	slug := slugify(req.Name)
	if slug == "" {
		slug = strings.ToLower(code)
	}
	err = h.deps.DB.Exec(`INSERT INTO instances
		(uuid, code, name, branch_name, slug, email, phone, address, password, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 1, NOW(), NOW())`,
		uuidV4(), code, req.Name, branchName, slug, req.Email, phone, address, hash).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Instance gagal disimpan.")
		return
	}
	httpx.JSON(w, http.StatusCreated, httpx.H{
		"message": "Instance berhasil disimpan.",
		"data": httpx.H{
			"code":           code,
			"name":           req.Name,
			"branch_name":    branchName,
			"password":       newPassword,
			"password_reset": true,
		},
	})
}

func preferString(provided *string, current sql.NullString) any {
	if provided != nil {
		return *provided
	}
	if current.Valid {
		return current.String
	}
	return nil
}

func hashPassword(plain string) (string, *httpError) {
	hash, err := bcrypt.GenerateFromPassword([]byte(plain), 12)
	if err != nil {
		return "", fail(http.StatusInternalServerError, "Password gagal dibuat.")
	}
	return string(hash), nil
}

func (h *handler) generateInstanceCode() (string, *httpError) {
	for i := 0; i < 20; i++ {
		code := "INST-" + randomUpper(4)
		var count int64
		_ = h.deps.DB.Table("instances").Where("code = ?", code).Count(&count).Error
		if count == 0 {
			return code, nil
		}
	}
	return "", fail(http.StatusInternalServerError, "Kode instance gagal dibuat.")
}

func (h *handler) instanceVerify(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code     string `json:"code"`
		Password string `json:"password"`
	}
	if herr := decodeJSON(r, &req); herr != nil {
		herr.write(w)
		return
	}
	fields := map[string][]string{}
	if strings.TrimSpace(req.Code) == "" {
		fields["code"] = []string{"The code field is required."}
	}
	if strings.TrimSpace(req.Password) == "" {
		fields["password"] = []string{"The password field is required."}
	}
	if len(fields) > 0 {
		httpx.Validation(w, fields)
		return
	}

	key := auth.ClientIP(r) + "|" + req.Code
	if !h.verify.Allow(key, 5, 60*time.Second) {
		w.Header().Set("Retry-After", "60")
		httpx.Err(w, http.StatusTooManyRequests, "Too Many Attempts.")
		return
	}

	var instance instanceRow
	err := h.deps.DB.Table("instances").
		Select("id, code, name, branch_name, email, phone, address, password").
		Where("code = ? AND deleted_at IS NULL", req.Code).Take(&instance).Error
	if err != nil || !instance.Password.Valid || !auth.CheckPassword(instance.Password.String, req.Password) {
		httpx.Err(w, http.StatusUnprocessableEntity, "Kode atau password salah.")
		return
	}

	httpx.JSON(w, http.StatusOK, httpx.H{
		"message": "Verified.",
		"data": httpx.H{
			"code":        instance.Code,
			"name":        instance.Name,
			"branch_name": nullStr(instance.BranchName),
			"email":       nullStr(instance.Email),
			"phone":       nullStr(instance.Phone),
			"address":     nullStr(instance.Address),
		},
	})
}

func (h *handler) instanceShow(w http.ResponseWriter, _ *http.Request) {
	var instance instanceRow
	err := h.deps.DB.Table("instances").
		Select("id, code, name, branch_name, email, phone, address").
		Where("deleted_at IS NULL").Order("id ASC").Take(&instance).Error
	if err != nil {
		httpx.Err(w, http.StatusNotFound, "Instance belum dikonfigurasi.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"data": httpx.H{
		"code":        instance.Code,
		"name":        instance.Name,
		"branch_name": nullStr(instance.BranchName),
		"email":       nullStr(instance.Email),
		"phone":       nullStr(instance.Phone),
		"address":     nullStr(instance.Address),
	}})
}
