package domain

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tickketz/pkg/apperr"
)

var (
	ErrNotReady         = apperr.NotFound("PAYMENT_NOT_READY", "Tagihan sedang disiapkan")
	ErrClosed           = apperr.Conflict("PAYMENT_CLOSED", "Tagihan ini sudah tidak bisa dibayar")
	ErrMockDisabled     = apperr.NotFound("NOT_FOUND", "Alamat tidak ditemukan")
	ErrBadSignature     = apperr.Forbidden("INVALID_SIGNATURE", "Tanda tangan tidak cocok")
	ErrBadNotification  = apperr.Invalid("INVALID_NOTIFICATION", "Isi notifikasi tidak valid")
	ErrAmountMismatch   = apperr.Invalid("AMOUNT_MISMATCH", "Jumlah pembayaran tidak cocok")
	ErrUnknownReference = apperr.NotFound("PAYMENT_NOT_FOUND", "Tagihan tidak ditemukan")
)

type Status string

const (
	StatusPending       Status = "pending"
	StatusSucceeded     Status = "succeeded"
	StatusFailed        Status = "failed"
	StatusVoided        Status = "voided"
	StatusRefundPending Status = "refund_pending"
	StatusRefunded      Status = "refunded"
)

type Payment struct {
	ID          uuid.UUID
	BookingID   uuid.UUID
	UserID      uuid.UUID
	AmountIDR   int64
	Status      Status
	ProviderRef string
	RedirectURL string
	ExpiresAt   time.Time
}

// Settle menerima uang yang masuk walau tagihannya sudah ditutup. Service booking
// yang memutuskan apakah uang itu harus dikembalikan.
func (p Payment) Settle(success bool) (next Status, changed bool) {
	switch {
	case success && (p.Status == StatusPending || p.Status == StatusFailed || p.Status == StatusVoided):
		return StatusSucceeded, true
	case !success && p.Status == StatusPending:
		return StatusFailed, true
	}
	return p.Status, false
}

type Charge struct {
	Ref         string
	RedirectURL string
}

type Outcome int

const (
	OutcomeIgnored Outcome = iota // belum ada keputusan, misalnya menunggu transfer
	OutcomeSuccess
	OutcomeFailure
)

// Notification adalah kabar dari penyedia yang keasliannya sudah diperiksa.
type Notification struct {
	DedupeKey string
	Ref       string
	AmountIDR int64
	Outcome   Outcome
}

type Provider interface {
	Name() string
	CreateCharge(ctx context.Context, p Payment) (Charge, error)
	ParseNotification(body []byte) (Notification, error)
	// Refund aman dipanggil berulang untuk tagihan yang sama.
	Refund(ctx context.Context, p Payment) error
}
