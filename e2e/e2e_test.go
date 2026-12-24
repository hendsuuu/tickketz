// Package e2e menguji sistem yang sedang berjalan lewat alamat publiknya, seperti
// yang dilakukan browser. Lihat README untuk cara menjalankannya.
package e2e

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
)

var (
	base    = strings.TrimRight(os.Getenv("E2E_API_URL"), "/") // misalnya https://localhost/api
	socket  = os.Getenv("E2E_WS_URL")                          // misalnya wss://localhost/ws
	mailpit = strings.TrimRight(os.Getenv("E2E_MAILPIT_URL"), "/")

	client = &http.Client{
		Timeout: 20 * time.Second,
		// #nosec G402 -- sertifikat lokal Caddy tidak dikenal Go; test ini hanya untuk localhost
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, MaxIdleConnsPerHost: 50},
	}
)

const password = "kereta malam ke solo"

func TestMain(m *testing.M) {
	if base == "" {
		fmt.Println("test e2e dilewati: E2E_API_URL belum diisi")
		return
	}
	if u, err := url.Parse(base); err != nil || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1") {
		fmt.Println("test e2e hanya boleh dijalankan ke localhost")
		os.Exit(1)
	}
	os.Exit(m.Run())
}

type person struct {
	t      *testing.T
	email  string
	cookie string
}

func (p *person) call(method, path string, in, out any, headers ...string) (int, string) {
	p.t.Helper()
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			p.t.Fatal(err)
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(p.t.Context(), method, base+path, body)
	if err != nil {
		p.t.Fatal(err)
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if p.cookie != "" {
		req.Header.Set("Cookie", p.cookie)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := client.Do(req)
	if err != nil {
		p.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	for _, c := range res.Cookies() {
		p.cookie = c.Name + "=" + c.Value
	}
	if out != nil && res.StatusCode/100 == 2 {
		if err := json.Unmarshal(raw, out); err != nil {
			p.t.Fatalf("%s %s: %v: %s", method, path, err, raw)
		}
	}
	var e struct {
		Error struct{ Code string } `json:"error"`
	}
	_ = json.Unmarshal(raw, &e)
	return res.StatusCode, e.Error.Code
}

func (p *person) must(want int, method, path string, in, out any, headers ...string) {
	p.t.Helper()
	if code, reason := p.call(method, path, in, out, headers...); code != want {
		p.t.Fatalf("%s %s: %d %s, seharusnya %d", method, path, code, reason, want)
	}
}

func newPerson(t *testing.T) *person {
	t.Helper()
	p := &person{t: t, email: "e2e-" + uuid.NewString() + "@example.test"}
	p.must(http.StatusCreated, "POST", "/v1/auth/register", map[string]string{"email": p.email, "password": password}, nil)
	return p
}

type seat struct {
	ID, Label, Status string
	Version           int64
}

type booking struct {
	ID        string
	Status    string
	TotalIDR  int64     `json:"total_idr"`
	ExpiresAt time.Time `json:"expires_at"`
	Seats     []struct{ Label string }
}

func openEvent(t *testing.T) string {
	t.Helper()
	var events []struct {
		ID          string
		SaleOpensAt time.Time `json:"sale_opens_at"`
	}
	(&person{t: t}).must(http.StatusOK, "GET", "/v1/events", nil, &events)
	for _, e := range events {
		if e.SaleOpensAt.Before(time.Now()) {
			return e.ID
		}
	}
	t.Fatal("tidak ada konser yang sedang dijual; jalankan seed dulu")
	return ""
}

func eventually(t *testing.T, limit time.Duration, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(300 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("tidak terjadi dalam %s: %s", limit, what)
}

func (p *person) enter(event string) {
	p.t.Helper()
	eventually(p.t, 30*time.Second, "mendapat giliran", func() bool {
		var turn struct{ Admitted bool }
		p.must(http.StatusOK, "POST", "/v1/events/"+event+"/queue", nil, &turn)
		return turn.Admitted
	})
}

// hold mencoba kursi lain bila kalah cepat, karena test di sini berjalan bersamaan di konser yang sama.
func (p *person) hold(event string, n int) (booking, []seat) {
	p.t.Helper()
	for range 10 {
		var all []seat
		p.must(http.StatusOK, "GET", "/v1/events/"+event+"/seats", nil, &all)
		free := slices.DeleteFunc(all, func(s seat) bool { return s.Status != "available" })
		if len(free) < n {
			p.t.Skipf("kursi tersisa %d, test ini butuh %d", len(free), n)
		}
		rand.Shuffle(len(free), func(i, j int) { free[i], free[j] = free[j], free[i] })
		ids := make([]string, n)
		for i := range ids {
			ids[i] = free[i].ID
		}
		var b booking
		code, reason := p.call("POST", "/v1/bookings", map[string]any{"event_id": event, "seat_ids": ids}, &b, "Idempotency-Key", uuid.NewString())
		if code == http.StatusCreated {
			return b, free[:n]
		}
		if reason != "SEAT_TAKEN" {
			p.t.Fatalf("menahan kursi: %d %s", code, reason)
		}
	}
	p.t.Fatal("sepuluh kali kalah cepat")
	return booking{}, nil
}

func (p *person) status(b booking) string {
	p.t.Helper()
	var now booking
	p.must(http.StatusOK, "GET", "/v1/bookings/"+b.ID, nil, &now)
	return now.Status
}

func (p *person) waitPayment(b booking) {
	p.t.Helper()
	eventually(p.t, 15*time.Second, "tagihan siap", func() bool {
		var pay struct {
			Status      string
			RedirectURL string `json:"redirect_url"`
		}
		code, _ := p.call("GET", "/v1/bookings/"+b.ID+"/payment", nil, &pay)
		return code == http.StatusOK && pay.RedirectURL != ""
	})
}

func inbox(t *testing.T, email, subject string) (count int) {
	t.Helper()
	res, err := client.Get(mailpit + "/api/v1/search?query=" + url.QueryEscape(`to:"`+email+`"`))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out struct{ Messages []struct{ Subject string } }
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	for _, m := range out.Messages {
		if strings.HasPrefix(m.Subject, subject) {
			count++
		}
	}
	return count
}

func TestBeliTiket(t *testing.T) {
	t.Parallel()
	event := openEvent(t)
	p, rival := newPerson(t), newPerson(t)

	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, socket+"?event_id="+event, &websocket.DialOptions{HTTPClient: client})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(1 << 20)
	var seats []seat
	waitSeat := func(status string) {
		t.Helper()
		for {
			_, raw, err := conn.Read(ctx)
			if err != nil {
				t.Fatalf("menunggu kursi menjadi %s: %v", status, err)
			}
			if strings.Contains(string(raw), seats[0].ID) && strings.Contains(string(raw), `"`+status+`"`) {
				return
			}
		}
	}

	if code, reason := p.call("POST", "/v1/bookings", map[string]any{"event_id": event, "seat_ids": []string{uuid.NewString()}}, nil, "Idempotency-Key", uuid.NewString()); code != http.StatusForbidden || reason != "NOT_ADMITTED" {
		t.Fatalf("menyerobot antrean: %d %s", code, reason)
	}
	p.enter(event)
	start := time.Now()
	b, picked := p.hold(event, 2)
	seats = picked
	waitSeat("held")
	if took := time.Since(start); took > time.Second {
		t.Errorf("perubahan kursi sampai ke browser setelah %s, targetnya di bawah 1 detik", took)
	} else {
		t.Logf("perubahan kursi sampai ke browser dalam %s", took.Round(time.Millisecond))
	}

	rival.enter(event)
	if code, reason := rival.call("POST", "/v1/bookings", map[string]any{"event_id": event, "seat_ids": []string{seats[0].ID}}, nil, "Idempotency-Key", uuid.NewString()); code != http.StatusConflict || reason != "SEAT_TAKEN" {
		t.Fatalf("kursi yang sama dijual dua kali: %d %s", code, reason)
	}
	rival.must(http.StatusNoContent, "DELETE", "/v1/events/"+event+"/queue", nil, nil)

	p.waitPayment(b)
	p.must(http.StatusNoContent, "POST", "/v1/mock-payments/"+b.ID, map[string]bool{"success": true}, nil)
	eventually(t, 15*time.Second, "booking lunas", func() bool { return p.status(b) == "paid" })
	waitSeat("sold")

	var tickets []struct {
		Code      string
		SeatLabel string `json:"seat_label"`
	}
	p.must(http.StatusOK, "GET", "/v1/bookings/"+b.ID+"/tickets", nil, &tickets)
	if len(tickets) != 2 || tickets[0].Code == tickets[1].Code {
		t.Fatalf("tiket: %+v", tickets)
	}
	(&person{t: t}).must(http.StatusOK, "GET", "/v1/tickets/"+tickets[0].Code, nil, nil)

	// Semua jalan menuju booking orang lain harus dijawab "tidak ditemukan".
	for _, c := range [][2]string{{"GET", ""}, {"DELETE", ""}, {"GET", "/payment"}, {"GET", "/tickets"}} {
		if code, _ := rival.call(c[0], "/v1/bookings/"+b.ID+c[1], nil, nil); code != http.StatusNotFound {
			t.Errorf("orang lain %s booking%s: %d", c[0], c[1], code)
		}
	}
	if code, _ := rival.call("POST", "/v1/mock-payments/"+b.ID, map[string]bool{"success": false}, nil); code != http.StatusNotFound {
		t.Errorf("orang lain mengubah pembayaran: %d", code)
	}

	if mailpit != "" {
		eventually(t, 20*time.Second, "email tiket masuk", func() bool { return inbox(t, p.email, "Tiket kamu") == 1 })
	}
}

func TestBayarGagalMelepasKursi(t *testing.T) {
	t.Parallel()
	event := openEvent(t)
	p := newPerson(t)
	p.enter(event)
	b, _ := p.hold(event, 1)
	p.waitPayment(b)
	p.must(http.StatusNoContent, "POST", "/v1/mock-payments/"+b.ID, map[string]bool{"success": false}, nil)
	eventually(t, 15*time.Second, "booking batal", func() bool { return p.status(b) == "cancelled" })
}

func TestBatalSendiri(t *testing.T) {
	t.Parallel()
	event := openEvent(t)
	p := newPerson(t)
	p.enter(event)
	b, _ := p.hold(event, 1)
	p.must(http.StatusNoContent, "DELETE", "/v1/bookings/"+b.ID, nil, nil)
	if got := p.status(b); got != "cancelled" {
		t.Fatalf("status %s", got)
	}
	// Setelah batal, orang yang sama boleh antre dan memesan lagi.
	p.enter(event)
	again, _ := p.hold(event, 1)
	p.must(http.StatusNoContent, "DELETE", "/v1/bookings/"+again.ID, nil, nil)
}

func TestUangTelatDikembalikan(t *testing.T) {
	t.Parallel()
	event := openEvent(t)
	p := newPerson(t)
	p.enter(event)
	b, _ := p.hold(event, 1)
	left := time.Until(b.ExpiresAt)
	if left > 45*time.Second {
		p.must(http.StatusNoContent, "DELETE", "/v1/bookings/"+b.ID, nil, nil)
		t.Skipf("batas bayar masih %s; jalankan server dengan HOLD_FOR=15s", left.Round(time.Second))
	}
	p.waitPayment(b)
	eventually(t, left+10*time.Second, "booking expired paling lambat 10 detik setelah batasnya", func() bool { return p.status(b) == "expired" })
	p.must(http.StatusNoContent, "POST", "/v1/mock-payments/"+b.ID, map[string]bool{"success": true}, nil)
	eventually(t, 20*time.Second, "dana dikembalikan", func() bool {
		var pay struct{ Status string }
		p.must(http.StatusOK, "GET", "/v1/bookings/"+b.ID+"/payment", nil, &pay)
		return pay.Status == "refunded"
	})
	if got := p.status(b); got != "expired" {
		t.Fatalf("booking menjadi %s", got)
	}
	if mailpit != "" {
		eventually(t, 20*time.Second, "email refund masuk", func() bool { return inbox(t, p.email, "Dana kamu dikembalikan") == 1 })
	}
}
