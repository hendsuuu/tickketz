package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"tickketz/pkg/events"
	"tickketz/pkg/worker"
)

var emails = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "notification_emails_total",
	Help: "Email yang dikirim, per hasil.",
}, []string{"kind", "result"})

const (
	KindTicket       = "ticket"
	KindRefundNotice = "refund_notice"
)

type Delivery struct {
	BookingID uuid.UUID
	Kind      string
	Recipient string
	Payload   []byte
}

type Store interface {
	Claim(ctx context.Context, limit int) ([]Delivery, error)
	MarkSent(ctx context.Context, bookingID uuid.UUID, kind string) error
}

type Mailer interface {
	SendTickets(ctx context.Context, to string, paid events.BookingPaid) error
	SendRefundNotice(ctx context.Context, to string, refund events.RefundRequired) error
}

type Service struct {
	store  Store
	mailer Mailer
}

func NewService(store Store, mailer Mailer) *Service { return &Service{store: store, mailer: mailer} }

func (s *Service) Run(ctx context.Context) error {
	return worker.Every(ctx, "email", time.Second, func(ctx context.Context) (bool, error) {
		n, err := s.SendDue(ctx)
		return n > 0, err
	})
}

func (s *Service) SendDue(ctx context.Context) (int, error) {
	due, err := s.store.Claim(ctx, 10)
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, d := range due {
		if err := s.send(ctx, d); err != nil {
			emails.WithLabelValues(d.Kind, "error").Inc()
			// Alamat email sengaja tidak dicatat.
			slog.ErrorContext(ctx, "email gagal, akan dicoba lagi", "booking_id", d.BookingID, "kind", d.Kind, "error", err)
			continue
		}
		emails.WithLabelValues(d.Kind, "ok").Inc()
		if err := s.store.MarkSent(ctx, d.BookingID, d.Kind); err != nil {
			return sent, err
		}
		sent++
	}
	return sent, nil
}

func (s *Service) send(ctx context.Context, d Delivery) error {
	switch d.Kind {
	case KindTicket:
		var paid events.BookingPaid
		if err := json.Unmarshal(d.Payload, &paid); err != nil {
			return err
		}
		return s.mailer.SendTickets(ctx, d.Recipient, paid)
	case KindRefundNotice:
		var refund events.RefundRequired
		if err := json.Unmarshal(d.Payload, &refund); err != nil {
			return err
		}
		return s.mailer.SendRefundNotice(ctx, d.Recipient, refund)
	}
	return fmt.Errorf("jenis email %q tidak dikenal", d.Kind)
}
