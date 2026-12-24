package provider

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"tickketz/services/payment/internal/domain"
)

type Midtrans struct {
	serverKey string
	snapURL   string
	apiURL    string
	finishURL string
	http      *http.Client
}

func NewMidtrans(serverKey, snapURL, apiURL, publicURL string) *Midtrans {
	return &Midtrans{
		serverKey: serverKey, snapURL: strings.TrimRight(snapURL, "/"), apiURL: strings.TrimRight(apiURL, "/"),
		finishURL: strings.TrimRight(publicURL, "/") + "/bookings/",
		http:      &http.Client{Timeout: 8 * time.Second},
	}
}

func (*Midtrans) Name() string { return "midtrans" }

func (m *Midtrans) CreateCharge(ctx context.Context, p domain.Payment) (domain.Charge, error) {
	// Midtrans menolak order_id yang pernah dipakai, jadi setiap percobaan diberi
	// akhiran acak. Hanya tautan yang tersimpan di database yang diberikan ke pembeli.
	ref := p.ID.String() + "-" + strings.ToLower(rand.Text()[:8])
	minutes := max(int(time.Until(p.ExpiresAt).Minutes()), 1)
	body := map[string]any{
		"transaction_details": map[string]any{"order_id": ref, "gross_amount": p.AmountIDR},
		"expiry":              map[string]any{"unit": "minutes", "duration": minutes},
		"callbacks":           map[string]any{"finish": m.finishURL + p.BookingID.String()},
	}
	var res struct {
		RedirectURL string `json:"redirect_url"`
	}
	if err := m.post(ctx, m.snapURL+"/snap/v1/transactions", body, &res); err != nil {
		return domain.Charge{}, fmt.Errorf("membuat tagihan midtrans: %w", err)
	}
	if u, err := url.Parse(res.RedirectURL); err != nil || u.Scheme != "https" || u.Host == "" {
		return domain.Charge{}, errors.New("midtrans mengembalikan tautan yang tidak valid")
	}
	return domain.Charge{Ref: ref, RedirectURL: res.RedirectURL}, nil
}

func (m *Midtrans) ParseNotification(body []byte) (domain.Notification, error) {
	var n struct {
		OrderID       string `json:"order_id"`
		TransactionID string `json:"transaction_id"`
		StatusCode    string `json:"status_code"`
		GrossAmount   string `json:"gross_amount"`
		Signature     string `json:"signature_key"`
		Status        string `json:"transaction_status"`
		FraudStatus   string `json:"fraud_status"`
	}
	if err := json.Unmarshal(body, &n); err != nil {
		return domain.Notification{}, domain.ErrBadNotification
	}
	sum := sha512.Sum512([]byte(n.OrderID + n.StatusCode + n.GrossAmount + m.serverKey))
	if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(strings.ToLower(n.Signature))) != 1 {
		return domain.Notification{}, domain.ErrBadSignature
	}
	whole, fraction, _ := strings.Cut(n.GrossAmount, ".")
	amount, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || strings.Trim(fraction, "0") != "" || n.TransactionID == "" {
		return domain.Notification{}, domain.ErrBadNotification
	}

	out := domain.Notification{
		DedupeKey: n.TransactionID + ":" + n.Status + ":" + n.FraudStatus,
		Ref:       n.OrderID, AmountIDR: amount,
	}
	switch n.Status {
	case "settlement":
		out.Outcome = domain.OutcomeSuccess
	case "capture":
		if n.FraudStatus == "accept" {
			out.Outcome = domain.OutcomeSuccess
		}
	case "cancel", "expire", "failure":
		out.Outcome = domain.OutcomeFailure
	}
	// "deny" sengaja diabaikan: di halaman Snap pembeli masih bisa mencoba cara bayar lain.
	return out, nil
}

func (m *Midtrans) Refund(ctx context.Context, p domain.Payment) error {
	body := map[string]any{"refund_key": p.ID.String(), "amount": p.AmountIDR, "reason": "Pembayaran masuk setelah batas waktu"}
	var res struct {
		StatusCode string `json:"status_code"`
	}
	if err := m.post(ctx, m.apiURL+"/v2/"+url.PathEscape(p.ProviderRef)+"/refund", body, &res); err != nil {
		return fmt.Errorf("refund midtrans: %w", err)
	}
	if res.StatusCode != "200" {
		return fmt.Errorf("refund midtrans ditolak dengan kode %q", res.StatusCode)
	}
	return nil
}

func (m *Midtrans) post(ctx context.Context, target string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.SetBasicAuth(m.serverKey, "")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	res, err := m.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if err != nil {
		return err
	}
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("status HTTP %d", res.StatusCode)
	}
	return json.Unmarshal(raw, out)
}
