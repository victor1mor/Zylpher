package api

import (
	"log/slog"
	"net/http"
	"regexp"
)

// errorRecorder lets writeDomainError hand the cause of a response to logServerErrors.
type errorRecorder interface {
	recordError(error)
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	err    error
}

func (r *statusRecorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(body []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(body)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (r *statusRecorder) recordError(err error) { r.err = err }

// logServerErrors logs every 5xx response, whose body only says "internal server error".
func (s *Server) logServerErrors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorder := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(recorder, r)
		if recorder.status < http.StatusInternalServerError {
			return
		}
		level := slog.LevelWarn
		if recorder.status == http.StatusInternalServerError {
			level = slog.LevelError
		}
		attrs := []any{"method", r.Method, "route", r.Pattern, "status", recorder.status}
		if name := r.PathValue("name"); name != "" {
			attrs = append(attrs, "session", name)
		}
		if recorder.err != nil {
			attrs = append(attrs, "error", redactNumbers(recorder.err.Error()))
		}
		s.log.Log(r.Context(), level, "request failed", attrs...)
	})
}

var longNumber = regexp.MustCompile(`\d{6,}`)

// redactNumbers keeps only the last four digits of phone numbers and JIDs found in errors.
func redactNumbers(text string) string {
	return longNumber.ReplaceAllStringFunc(text, func(number string) string {
		return "***" + number[len(number)-4:]
	})
}
