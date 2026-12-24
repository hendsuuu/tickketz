// Package apperr berisi kegagalan yang boleh dijelaskan ke pengguna.
// Error lain dianggap gangguan internal dan isinya tidak pernah dikirim keluar.
package apperr

import (
	"context"
	"errors"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Error struct {
	Code    codes.Code
	Reason  string
	Message string
}

func (e *Error) Error() string { return e.Reason + ": " + e.Message }

func Invalid(reason, message string) *Error {
	return &Error{codes.InvalidArgument, reason, message}
}

func Forbidden(reason, message string) *Error {
	return &Error{codes.PermissionDenied, reason, message}
}

func NotFound(reason, message string) *Error {
	return &Error{codes.NotFound, reason, message}
}

func Conflict(reason, message string) *Error {
	return &Error{codes.FailedPrecondition, reason, message}
}

// ToStatus mengembalikan known=false untuk gangguan internal yang perlu dicatat.
func ToStatus(err error) (st *status.Status, known bool) {
	var e *Error
	switch {
	case errors.As(err, &e):
		st := status.New(e.Code, e.Message)
		if detailed, err := st.WithDetails(&errdetails.ErrorInfo{Reason: e.Reason}); err == nil {
			st = detailed
		}
		return st, true
	case errors.Is(err, context.DeadlineExceeded):
		return status.New(codes.DeadlineExceeded, "waktu habis"), true
	case errors.Is(err, context.Canceled):
		return status.New(codes.Canceled, "dibatalkan"), true
	}
	return status.New(codes.Internal, "kesalahan internal"), false
}

func Reason(err error) string {
	for _, d := range status.Convert(err).Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			return info.GetReason()
		}
	}
	return ""
}
