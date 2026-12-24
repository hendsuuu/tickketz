package grpcserver

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	paymentv1 "tickketz/gen/payment/v1"
	"tickketz/services/payment/internal/app"
	"tickketz/services/payment/internal/domain"
)

type Server struct {
	paymentv1.UnimplementedPaymentServiceServer
	svc *app.Service
}

func New(svc *app.Service) *Server { return &Server{svc: svc} }

func parse(bookingID, userID string) (uuid.UUID, uuid.UUID, error) {
	b, err := uuid.Parse(bookingID)
	if err != nil {
		return uuid.Nil, uuid.Nil, domain.ErrNotReady
	}
	u, err := uuid.Parse(userID)
	if err != nil {
		return uuid.Nil, uuid.Nil, domain.ErrNotReady
	}
	return b, u, nil
}

var statuses = map[domain.Status]paymentv1.PaymentStatus{
	domain.StatusPending:       paymentv1.PaymentStatus_PAYMENT_STATUS_PENDING,
	domain.StatusSucceeded:     paymentv1.PaymentStatus_PAYMENT_STATUS_SUCCEEDED,
	domain.StatusFailed:        paymentv1.PaymentStatus_PAYMENT_STATUS_FAILED,
	domain.StatusVoided:        paymentv1.PaymentStatus_PAYMENT_STATUS_VOIDED,
	domain.StatusRefundPending: paymentv1.PaymentStatus_PAYMENT_STATUS_REFUND_PENDING,
	domain.StatusRefunded:      paymentv1.PaymentStatus_PAYMENT_STATUS_REFUNDED,
}

func (s *Server) GetPayment(ctx context.Context, req *paymentv1.GetPaymentRequest) (*paymentv1.GetPaymentResponse, error) {
	bookingID, userID, err := parse(req.GetBookingId(), req.GetUserId())
	if err != nil {
		return nil, err
	}
	p, err := s.svc.Payment(ctx, bookingID, userID)
	if err != nil {
		return nil, err
	}
	return &paymentv1.GetPaymentResponse{Payment: &paymentv1.Payment{
		Id: p.ID.String(), BookingId: p.BookingID.String(), AmountIdr: p.AmountIDR,
		Status: statuses[p.Status], RedirectUrl: p.RedirectURL, ExpiresAt: timestamppb.New(p.ExpiresAt),
	}}, nil
}

func (s *Server) CompleteMockPayment(ctx context.Context, req *paymentv1.CompleteMockPaymentRequest) (*paymentv1.CompleteMockPaymentResponse, error) {
	bookingID, userID, err := parse(req.GetBookingId(), req.GetUserId())
	if err != nil {
		return nil, err
	}
	if err := s.svc.CompleteMock(ctx, bookingID, userID, req.GetSuccess()); err != nil {
		return nil, err
	}
	return &paymentv1.CompleteMockPaymentResponse{}, nil
}

func (s *Server) HandleNotification(ctx context.Context, req *paymentv1.HandleNotificationRequest) (*paymentv1.HandleNotificationResponse, error) {
	if err := s.svc.HandleNotification(ctx, req.GetBody()); err != nil {
		return nil, err
	}
	return &paymentv1.HandleNotificationResponse{}, nil
}
