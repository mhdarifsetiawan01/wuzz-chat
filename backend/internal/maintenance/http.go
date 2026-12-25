package maintenance

import (
	"encoding/json"
	"errors"
	"net/http"
)

var ErrUnavailable = errors.New("application maintenance")

func Respond(w http.ResponseWriter, mode string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Retry-After", "60")
	w.WriteHeader(http.StatusServiceUnavailable)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"code": ResponseCode, "maintenance_mode": mode,
		"error": "Wuzz Chat sedang dalam pemeliharaan.",
	})
}
