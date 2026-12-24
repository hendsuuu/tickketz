package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"tickketz/pkg/apperr"
	"tickketz/pkg/telemetry"
)

const maxBody = 16 << 10

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		TraceID string `json:"trace_id,omitempty"`
	} `json:"error"`
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		slog.Error("menyusun jawaban", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_, _ = w.Write(body)
}

func writeError(w http.ResponseWriter, r *http.Request, httpCode int, code, message string) {
	var body errorBody
	body.Error.Code, body.Error.Message = code, message
	body.Error.TraceID = telemetry.TraceID(r.Context())
	writeJSON(w, httpCode, body)
}

var clientErrors = map[codes.Code]int{
	codes.InvalidArgument:    http.StatusBadRequest,
	codes.PermissionDenied:   http.StatusForbidden,
	codes.NotFound:           http.StatusNotFound,
	codes.FailedPrecondition: http.StatusConflict,
}

// fail tidak pernah mengirim rincian gangguan internal ke pengguna, hanya ke log.
func fail(w http.ResponseWriter, r *http.Request, err error) {
	st, ok := status.FromError(err)
	if !ok {
		st, _ = apperr.ToStatus(err)
	}
	if code, ok := clientErrors[st.Code()]; ok {
		if reason := apperr.Reason(st.Err()); reason != "" {
			writeError(w, r, code, reason, st.Message())
			return
		}
	}
	if st.Code() == codes.Canceled {
		w.WriteHeader(499) // pengunjung menutup koneksi lebih dulu
		return
	}
	slog.ErrorContext(r.Context(), "request gagal", "path", r.URL.Path, "error", err)
	if st.Code() == codes.Unavailable || st.Code() == codes.DeadlineExceeded {
		writeError(w, r, http.StatusServiceUnavailable, "UNAVAILABLE", "Layanan sedang sibuk, coba lagi")
		return
	}
	writeError(w, r, http.StatusInternalServerError, "INTERNAL", "Terjadi gangguan, coba lagi")
}

func readJSON(w http.ResponseWriter, r *http.Request, into any) bool {
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
		writeError(w, r, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Content-Type harus application/json")
		return false
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	err := dec.Decode(into)
	if err == nil {
		if _, extra := dec.Token(); !errors.Is(extra, io.EOF) {
			err = errors.New("ada data tambahan")
		}
	}
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		writeError(w, r, http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE", "Isi request terlalu besar")
		return false
	}
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "INVALID_BODY", "Isi request tidak valid")
		return false
	}
	return true
}
