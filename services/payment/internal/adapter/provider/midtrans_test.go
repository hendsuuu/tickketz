package provider

import (
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tickketz/services/payment/internal/domain"
)

const key = "kunci-server-untuk-uji"

func signed(changes map[string]string) []byte {
	n := map[string]string{
		"order_id": "ord-1", "transaction_id": "trx-1", "status_code": "200",
		"gross_amount": "150000.00", "transaction_status": "settlement", "fraud_status": "accept",
	}
	for k, v := range changes {
		n[k] = v
	}
	if n["signature_key"] == "" {
		sum := sha512.Sum512([]byte(n["order_id"] + n["status_code"] + n["gross_amount"] + key))
		n["signature_key"] = hex.EncodeToString(sum[:])
	}
	body, _ := json.Marshal(n)
	return body
}

func TestParseNotification(t *testing.T) {
	m := NewMidtrans(key, "", "", "")
	cases := []struct {
		name    string
		changes map[string]string
		outcome domain.Outcome
		err     error
	}{
		{"lunas", nil, domain.OutcomeSuccess, nil},
		{"kartu diterima", map[string]string{"transaction_status": "capture"}, domain.OutcomeSuccess, nil},
		{"kartu diperiksa", map[string]string{"transaction_status": "capture", "fraud_status": "challenge"}, domain.OutcomeIgnored, nil},
		{"menunggu", map[string]string{"transaction_status": "pending"}, domain.OutcomeIgnored, nil},
		{"ditolak bank", map[string]string{"transaction_status": "deny"}, domain.OutcomeIgnored, nil},
		{"kedaluwarsa", map[string]string{"transaction_status": "expire"}, domain.OutcomeFailure, nil},
		{"tanda tangan palsu", map[string]string{"signature_key": strings.Repeat("a", 128)}, 0, domain.ErrBadSignature},
		{"jumlah pecahan", map[string]string{"gross_amount": "150000.50"}, 0, domain.ErrBadNotification},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			n, err := m.ParseNotification(signed(c.changes))
			if !errors.Is(err, c.err) || (err == nil && (n.Outcome != c.outcome || n.AmountIDR != 150_000 || n.Ref != "ord-1")) {
				t.Fatalf("hasil %+v (%v)", n, err)
			}
		})
	}

	// Mengubah jumlah tanpa kunci membuat tanda tangan tidak cocok.
	tampered := strings.Replace(string(signed(nil)), "150000.00", "1.00", 1)
	if _, err := m.ParseNotification([]byte(tampered)); !errors.Is(err, domain.ErrBadSignature) {
		t.Fatalf("jumlah yang diubah diterima: %v", err)
	}
	if _, err := m.ParseNotification([]byte("bukan json")); !errors.Is(err, domain.ErrBadNotification) {
		t.Fatalf("isi rusak: %v", err)
	}
}

func TestChargeDanRefund(t *testing.T) {
	p := domain.Payment{ID: uuid.New(), BookingID: uuid.New(), AmountIDR: 150_000, ExpiresAt: time.Now().Add(5 * time.Minute)}
	redirect := "https://bayar.example.test/abc"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, _, _ := r.BasicAuth(); user != key {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch {
		case r.URL.Path == "/snap/v1/transactions":
			details := body["transaction_details"].(map[string]any)
			if !strings.HasPrefix(details["order_id"].(string), p.ID.String()) || details["gross_amount"].(float64) != 150_000 {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"redirect_url": redirect})
		case r.URL.Path == "/v2/ref-1/refund" && body["refund_key"] == p.ID.String():
			_ = json.NewEncoder(w).Encode(map[string]string{"status_code": "200"})
		default:
			_ = json.NewEncoder(w).Encode(map[string]string{"status_code": "412"})
		}
	}))
	defer srv.Close()

	m := NewMidtrans(key, srv.URL, srv.URL, "https://tickketz.example.test")
	first, err := m.CreateCharge(t.Context(), p)
	if err != nil || first.RedirectURL != redirect {
		t.Fatalf("tagihan %+v (%v)", first, err)
	}
	if second, _ := m.CreateCharge(t.Context(), p); second.Ref == first.Ref {
		t.Fatal("percobaan ulang memakai order_id yang sama")
	}
	redirect = "javascript:alert(1)"
	if _, err := m.CreateCharge(t.Context(), p); err == nil {
		t.Fatal("tautan berbahaya diterima")
	}
	p.ProviderRef = "ref-1"
	if err := m.Refund(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	p.ProviderRef = "ref-lain"
	if err := m.Refund(t.Context(), p); err == nil {
		t.Fatal("refund yang ditolak dianggap berhasil")
	}
	if _, err := NewMidtrans("salah", srv.URL, srv.URL, "").CreateCharge(t.Context(), p); err == nil || strings.Contains(err.Error(), "salah") {
		t.Fatalf("kunci salah: %v", err)
	}
}
