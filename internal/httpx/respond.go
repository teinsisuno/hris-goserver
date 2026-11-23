package httpx

import (
	"encoding/json"
	"net/http"
)

type H map[string]any

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func Data(w http.ResponseWriter, v any) {
	JSON(w, http.StatusOK, H{"data": v})
}

func Err(w http.ResponseWriter, status int, message string) {
	JSON(w, status, H{"message": message})
}

func Validation(w http.ResponseWriter, fields map[string][]string) {
	msg := "The given data was invalid."
	for _, list := range fields {
		if len(list) > 0 {
			msg = list[0]
			break
		}
	}
	JSON(w, http.StatusUnprocessableEntity, H{"message": msg, "errors": fields})
}

func OK(w http.ResponseWriter, message string) {
	JSON(w, http.StatusOK, H{"message": message})
}

// Collection mirrors Laravel's ResourceCollection paginator envelope.
func Collection(data any, total, perPage, currentPage int) H {
	lastPage := 0
	if perPage > 0 {
		lastPage = (total + perPage - 1) / perPage
	}
	return H{
		"data": data,
		"links": H{
			"first": pageLink(1, perPage),
			"last":  pageLink(lastPage, perPage),
			"prev":  nil,
			"next":  nil,
		},
		"meta": H{
			"current_page": currentPage,
			"from":         nil,
			"last_page":    lastPage,
			"per_page":     perPage,
			"to":           nil,
			"total":        total,
		},
	}
}

func pageLink(page, perPage int) string {
	return ""
}

func PageParams(r *http.Request, defaultPerPage int) (page, perPage int) {
	page = intParam(r, "page", 1)
	perPage = intParam(r, "per_page", defaultPerPage)
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 500 {
		perPage = defaultPerPage
	}
	return
}
