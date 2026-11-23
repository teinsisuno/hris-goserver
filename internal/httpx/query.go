package httpx

import (
	"net/http"
	"strconv"
)

func intParam(r *http.Request, key string, fallback int) int {
	v := r.URL.Query().Get(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func QueryInt(r *http.Request, key string, fallback int) int {
	return intParam(r, key, fallback)
}

func Query(r *http.Request, key string) string {
	return r.URL.Query().Get(key)
}

func BoolParam(r *http.Request, key string) bool {
	v := r.URL.Query().Get(key)
	return v == "1" || v == "true" || v == "on"
}
