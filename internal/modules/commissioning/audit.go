package commissioning

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"

	"hris/internal/auth"
)

func currentUserID(r *http.Request) int64 {
	if user := auth.UserFrom(r.Context()); user != nil {
		return user.ID
	}
	return 0
}

func (h *handler) writeAudit(r *http.Request, action, modelType string, modelID int64, oldValue, newValue any) {
	oldJSON, _ := json.Marshal(oldValue)
	newJSON, _ := json.Marshal(newValue)
	var userID any
	if user := auth.UserFrom(r.Context()); user != nil {
		userID = user.ID
	}
	err := h.deps.DB.Exec("INSERT INTO audit_logs "+
		"(uuid, `context`, user_id, action, module, model_type, model_id, old_values, new_values, ip_address, user_agent, created_at, updated_at) "+
		"VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NOW(), NOW())",
		newUUID(), "commissioning", userID, action, "commissioning", modelType, modelID,
		string(oldJSON), string(newJSON), auth.ClientIP(r), strings.TrimSpace(r.UserAgent())).Error
	if err != nil {
		log.Printf("commissioning audit: %v", err)
	}
}
