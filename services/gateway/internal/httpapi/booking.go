package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	bookingv1 "tickketz/gen/booking/v1"
	paymentv1 "tickketz/gen/payment/v1"
	"tickketz/pkg/apperr"
	"tickketz/services/gateway/internal/users"
)

func audit(r *http.Request, action, target string) {
	slog.InfoContext(r.Context(), "audit", "aksi", action, "user_id", sessionFrom(r.Context()).UserID, "target", target)
}

func (a *API) joinQueue(w http.ResponseWriter, r *http.Request) {
	res, err := a.Bookings.JoinQueue(r.Context(), &bookingv1.JoinQueueRequest{EventId: r.PathValue("id"), UserId: userID(r)})
	if err != nil {
		fail(w, r, err)
		return
	}
	out := struct {
		Admitted       bool       `json:"admitted"`
		Position       int64      `json:"position"`
		AdmittedUntil  *time.Time `json:"admitted_until,omitempty"`
		SeatsAvailable int32      `json:"seats_available"`
	}{Admitted: res.GetAdmitted(), Position: res.GetPosition(), SeatsAvailable: res.GetSeatsAvailable()}
	if res.GetAdmitted() {
		until := res.GetAdmittedUntil().AsTime()
		out.AdmittedUntil = &until
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) leaveQueue(w http.ResponseWriter, r *http.Request) {
	if _, err := a.Bookings.LeaveQueue(r.Context(), &bookingv1.LeaveQueueRequest{EventId: r.PathValue("id"), UserId: userID(r)}); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type bookedSeatJSON struct {
	SeatID   string `json:"seat_id"`
	Label    string `json:"label"`
	PriceIDR int64  `json:"price_idr"`
}

type bookingJSON struct {
	ID         string           `json:"id"`
	EventID    string           `json:"event_id"`
	EventTitle string           `json:"event_title"`
	Status     string           `json:"status"`
	TotalIDR   int64            `json:"total_idr"`
	ExpiresAt  time.Time        `json:"expires_at"`
	CreatedAt  time.Time        `json:"created_at"`
	Seats      []bookedSeatJSON `json:"seats"`
}

var bookingStatusName = map[bookingv1.BookingStatus]string{
	bookingv1.BookingStatus_BOOKING_STATUS_PENDING_PAYMENT: "pending_payment",
	bookingv1.BookingStatus_BOOKING_STATUS_PAID:            "paid",
	bookingv1.BookingStatus_BOOKING_STATUS_EXPIRED:         "expired",
	bookingv1.BookingStatus_BOOKING_STATUS_CANCELLED:       "cancelled",
}

func toBookingJSON(b *bookingv1.Booking) bookingJSON {
	out := bookingJSON{
		ID: b.GetId(), EventID: b.GetEventId(), EventTitle: b.GetEventTitle(), Status: bookingStatusName[b.GetStatus()],
		TotalIDR: b.GetTotalIdr(), ExpiresAt: b.GetExpiresAt().AsTime(), CreatedAt: b.GetCreatedAt().AsTime(),
		Seats: make([]bookedSeatJSON, 0, len(b.GetSeats())),
	}
	for _, s := range b.GetSeats() {
		out.Seats = append(out.Seats, bookedSeatJSON{SeatID: s.GetSeatId(), Label: s.GetLabel(), PriceIDR: s.GetPriceIdr()})
	}
	return out
}

func (a *API) createBooking(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Idempotency-Key")
	if _, err := uuid.Parse(key); err != nil || len(key) != 36 {
		writeError(w, r, http.StatusBadRequest, "INVALID_IDEMPOTENCY_KEY", "Header Idempotency-Key harus berupa UUID")
		return
	}
	var req struct {
		EventID string   `json:"event_id"`
		SeatIDs []string `json:"seat_ids"`
	}
	if !readJSON(w, r, &req) {
		return
	}

	// Pemilik dan alamat email selalu dari sesi, tidak pernah dari isi request.
	u, err := a.Users.ByID(r.Context(), sessionFrom(r.Context()).UserID)
	if errors.Is(err, users.ErrNotFound) {
		writeError(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "Silakan masuk dulu")
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	res, err := a.Bookings.CreateBooking(r.Context(), &bookingv1.CreateBookingRequest{
		UserId: u.ID.String(), ContactEmail: u.Email, EventId: req.EventID, SeatIds: req.SeatIDs, IdempotencyKey: key,
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toBookingJSON(res.GetBooking()))
}

func (a *API) listBookings(w http.ResponseWriter, r *http.Request) {
	res, err := a.Bookings.ListBookings(r.Context(), &bookingv1.ListBookingsRequest{UserId: userID(r)})
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]bookingJSON, 0, len(res.GetBookings()))
	for _, b := range res.GetBookings() {
		out = append(out, toBookingJSON(b))
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) getBooking(w http.ResponseWriter, r *http.Request) {
	res, err := a.Bookings.GetBooking(r.Context(), &bookingv1.GetBookingRequest{BookingId: r.PathValue("id"), UserId: userID(r)})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toBookingJSON(res.GetBooking()))
}

func (a *API) cancelBooking(w http.ResponseWriter, r *http.Request) {
	if _, err := a.Bookings.CancelBooking(r.Context(), &bookingv1.CancelBookingRequest{BookingId: r.PathValue("id"), UserId: userID(r)}); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type ticketJSON struct {
	Code       string    `json:"code"`
	EventID    string    `json:"event_id"`
	EventTitle string    `json:"event_title"`
	Venue      string    `json:"venue"`
	StartsAt   time.Time `json:"starts_at"`
	SeatLabel  string    `json:"seat_label"`
}

func toTicketJSON(t *bookingv1.Ticket) ticketJSON {
	return ticketJSON{t.GetCode(), t.GetEventId(), t.GetEventTitle(), t.GetVenue(), t.GetStartsAt().AsTime(), t.GetSeatLabel()}
}

func (a *API) listTickets(w http.ResponseWriter, r *http.Request) {
	res, err := a.Bookings.ListTickets(r.Context(), &bookingv1.ListTicketsRequest{BookingId: r.PathValue("id"), UserId: userID(r)})
	if err != nil {
		fail(w, r, err)
		return
	}
	out := make([]ticketJSON, 0, len(res.GetTickets()))
	for _, t := range res.GetTickets() {
		out = append(out, toTicketJSON(t))
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) getTicket(w http.ResponseWriter, r *http.Request) {
	res, err := a.Bookings.GetTicket(r.Context(), &bookingv1.GetTicketRequest{Code: r.PathValue("code")})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toTicketJSON(res.GetTicket()))
}

var paymentStatusName = map[paymentv1.PaymentStatus]string{
	paymentv1.PaymentStatus_PAYMENT_STATUS_PENDING:        "pending",
	paymentv1.PaymentStatus_PAYMENT_STATUS_SUCCEEDED:      "succeeded",
	paymentv1.PaymentStatus_PAYMENT_STATUS_FAILED:         "failed",
	paymentv1.PaymentStatus_PAYMENT_STATUS_VOIDED:         "voided",
	paymentv1.PaymentStatus_PAYMENT_STATUS_REFUND_PENDING: "refund_pending",
	paymentv1.PaymentStatus_PAYMENT_STATUS_REFUNDED:       "refunded",
}

// getPayment memastikan booking milik pengguna lebih dulu, sehingga tagihan yang
// belum dibuat (202) bisa dibedakan dari booking milik orang lain (404).
func (a *API) getPayment(w http.ResponseWriter, r *http.Request) {
	booking, err := a.Bookings.GetBooking(r.Context(), &bookingv1.GetBookingRequest{BookingId: r.PathValue("id"), UserId: userID(r)})
	if err != nil {
		fail(w, r, err)
		return
	}
	// Halaman booking menanyakan ini berulang kali, jadi service payment yang mati
	// cepat dilaporkan, bukan ditunggu sampai batas waktu request.
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	res, err := a.Payments.GetPayment(ctx, &paymentv1.GetPaymentRequest{BookingId: booking.GetBooking().GetId(), UserId: userID(r)}, grpc.WaitForReady(false))
	if apperr.Reason(err) == "PAYMENT_NOT_READY" {
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "preparing"})
		return
	}
	if code := status.Code(err); code == codes.Unavailable || code == codes.DeadlineExceeded {
		slog.WarnContext(r.Context(), "service payment tidak menjawab", "error", err)
		writeError(w, r, http.StatusServiceUnavailable, "PAYMENT_UNAVAILABLE", "Layanan pembayaran sedang terganggu. Kursimu tetap ditahan")
		return
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	p := res.GetPayment()
	writeJSON(w, http.StatusOK, map[string]any{
		"status": paymentStatusName[p.GetStatus()], "amount_idr": p.GetAmountIdr(),
		"redirect_url": p.GetRedirectUrl(),
	})
}

func (a *API) completeMockPayment(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Success bool `json:"success"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	_, err := a.Payments.CompleteMockPayment(r.Context(), &paymentv1.CompleteMockPaymentRequest{
		BookingId: r.PathValue("id"), UserId: userID(r), Success: req.Success,
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// midtransWebhook meneruskan isi asli, karena service payment yang memeriksa tanda tangannya.
func (a *API) midtransWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, r, http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE", "Isi request terlalu besar")
		return
	}
	if _, err := a.Payments.HandleNotification(r.Context(), &paymentv1.HandleNotificationRequest{Body: body}); err != nil {
		if reason := apperr.Reason(err); reason != "" {
			slog.WarnContext(r.Context(), "webhook ditolak", "alasan", reason, "ip", a.clientIP(r))
		}
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}
