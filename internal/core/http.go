// Ответы HTTP API в JSON — одни и те же для всех пакетов с маршрутами.
package core

import (
	"encoding/json"
	"net/http"
)

func Reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func Fail(w http.ResponseWriter, status int, err error) {
	Reply(w, status, map[string]string{"error": err.Error()})
}
