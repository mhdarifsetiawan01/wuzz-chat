package api

import (
	"log"
	"strings"
	"unicode/utf8"
)

const maxSanitizedLogBytes = 512

var logLineReplacer = strings.NewReplacer("\r", " ", "\n", " ", "\t", " ")

var internalErrorLeakMarkers = []string{
	"pq:",
	"pgx:",
	"sql:",
	"sqlite",
	"sql logic error",
	"sqlstate",
	"no rows in result set",
	"constraint failed",
	"duplicate key value",
	"violates ",
	"database is locked",
	"database table is locked",
	"no such table",
	"no such column",
	"deadlock detected",
	"too many clients",
	"syntax error at or near",
	"bad connection",
	"dial tcp",
	"dial unix",
	"read tcp",
	"write tcp",
	"connection refused",
	"connection reset",
	"broken pipe",
	"network is unreachable",
	"no such host",
	"i/o timeout",
	"tls:",
	"x509:",
	"context deadline exceeded",
	"context canceled",
	"unexpected eof",
	": eof",
	"json: cannot unmarshal",
	"invalid character",
	"illegal base64",
	"strconv.",
	"parsing time",
	"gagal query",
	"gagal scan",
	"gagal insert",
	"gagal update",
	"gagal delete",
	"bcrypt:",
	"driver:",
	"panic:",
	"nil pointer",
	"invalid memory address",
	"index out of range",
	"slice bounds out of range",
	"runtime error:",
}

func sanitizeLogLine(raw string) string {
	cleaned := strings.TrimSpace(logLineReplacer.Replace(raw))
	if len(cleaned) > maxSanitizedLogBytes {
		cleaned = cleaned[:maxSanitizedLogBytes] + "...(truncated)"
	}
	return cleaned
}

func isInternalErrorLeak(msg string) bool {
	trimmed := strings.TrimSpace(msg)
	if trimmed == "" || utf8.RuneCountInString(trimmed) > 260 {
		return true
	}
	lower := strings.ToLower(trimmed)
	for _, marker := range internalErrorLeakMarkers {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

// logAndFallback500 selalu mengembalikan fallback ramah pengguna untuk HTTP 500
// (0% refleksi err.Error() ke client), sambil mencatat error asli secara aman di log server.
func logAndFallback500(err error, fallback string) string {
	if err != nil {
		log.Printf("[api] internal 500 (%s): %s", sanitizeLogLine(fallback), sanitizeLogLine(err.Error()))
	}
	return fallback
}

// safePublicErrorNoLog sama seperti safePublicError namun tidak menulis log ulang
// (dipakai pada jalur yang sudah me-log error sebelumnya agar tidak double-logging di VPS).
func safePublicErrorNoLog(err error, fallback string) string {
	if err == nil {
		return fallback
	}
	raw := strings.TrimSpace(err.Error())
	if isInternalErrorLeak(raw) {
		return fallback
	}
	return raw
}

// safePublicError menyembunyikan detail teknis/SQL/jaringan dari respons HTTP 4xx sambil tetap
// mencatat error aslinya di server log. Pesan validasi domain yang ramah tetap diteruskan.
func safePublicError(err error, fallback string) string {
	if err == nil {
		return fallback
	}
	raw := strings.TrimSpace(err.Error())
	if isInternalErrorLeak(raw) {
		log.Printf("[api] masked internal error (%s): %s", sanitizeLogLine(fallback), sanitizeLogLine(raw))
		return fallback
	}
	return raw
}
