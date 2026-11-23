package misc

import (
	"net/http"
	"strings"

	"hris/internal/auth"
	"hris/internal/httpx"
)

func (h *handler) pushSubscribe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			Auth   string `json:"auth"`
			P256DH string `json:"p256dh"`
		} `json:"keys"`
	}
	if herr := decodeJSON(r, &req); herr != nil {
		herr.write(w)
		return
	}
	fields := map[string][]string{}
	if strings.TrimSpace(req.Endpoint) == "" {
		fields["endpoint"] = []string{"The endpoint field is required."}
	}
	if strings.TrimSpace(req.Keys.Auth) == "" {
		fields["keys.auth"] = []string{"The keys.auth field is required."}
	}
	if strings.TrimSpace(req.Keys.P256DH) == "" {
		fields["keys.p256dh"] = []string{"The keys.p256dh field is required."}
	}
	if len(fields) > 0 {
		httpx.Validation(w, fields)
		return
	}

	user := auth.UserFrom(r.Context())
	err := h.deps.DB.Exec(`INSERT INTO push_subscriptions
		(subscribable_type, subscribable_id, endpoint, public_key, auth_token, content_encoding, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, NULL, NOW(), NOW())
		ON DUPLICATE KEY UPDATE
			subscribable_type = VALUES(subscribable_type),
			subscribable_id = VALUES(subscribable_id),
			public_key = VALUES(public_key),
			auth_token = VALUES(auth_token),
			updated_at = NOW()`,
		auth.UserModelType, user.ID, req.Endpoint, req.Keys.P256DH, req.Keys.Auth).Error
	if err != nil {
		httpx.Err(w, http.StatusInternalServerError, "Gagal menyimpan langganan push.")
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.H{"success": true})
}
