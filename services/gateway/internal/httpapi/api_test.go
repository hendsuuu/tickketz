package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	bookingv1 "tickketz/gen/booking/v1"
	eventv1 "tickketz/gen/event/v1"
	paymentv1 "tickketz/gen/payment/v1"
	"tickketz/pkg/apperr"
	"tickketz/pkg/testkit"
	"tickketz/services/gateway/internal/auth"
	"tickketz/services/gateway/internal/ratelimit"
	"tickketz/services/gateway/internal/users"
	"tickketz/services/gateway/migrations"
)

func TestMain(m *testing.M) {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	os.Exit(m.Run())
}

const password = "kereta malam ke solo"

// Backend palsu mencatat apa yang diterima, supaya test bisa memeriksa identitas yang diteruskan.
type fakeEvents struct {
	eventv1.EventServiceClient
	includeDrafts atomic.Bool
}

func (f *fakeEvents) ListEvents(_ context.Context, in *eventv1.ListEventsRequest, _ ...grpc.CallOption) (*eventv1.ListEventsResponse, error) {
	f.includeDrafts.Store(in.GetIncludeDrafts())
	return &eventv1.ListEventsResponse{}, nil
}

func (f *fakeEvents) GetEvent(_ context.Context, in *eventv1.GetEventRequest, _ ...grpc.CallOption) (*eventv1.GetEventResponse, error) {
	if in.GetIncludeDrafts() {
		return nil, status.Error(codes.Internal, "rancangan bocor")
	}
	return nil, status.Error(codes.Internal, "dial tcp 10.0.0.5:5432: password authentication failed")
}

func (f *fakeEvents) ListSeats(context.Context, *eventv1.ListSeatsRequest, ...grpc.CallOption) (*eventv1.ListSeatsResponse, error) {
	return &eventv1.ListSeatsResponse{Seats: []*eventv1.Seat{{Id: "k1", Label: "A-1", PriceIdr: 5}, {Id: "k2", Label: "A-2", PriceIdr: 5}}}, nil
}

func (f *fakeEvents) CreateEvent(_ context.Context, in *eventv1.CreateEventRequest, _ ...grpc.CallOption) (*eventv1.CreateEventResponse, error) {
	return &eventv1.CreateEventResponse{Event: &eventv1.Event{Id: uuid.NewString(), Title: in.GetTitle(), Simulation: in.GetSimulation()}}, nil
}

func (f *fakeEvents) PublishEvent(context.Context, *eventv1.PublishEventRequest, ...grpc.CallOption) (*eventv1.PublishEventResponse, error) {
	return &eventv1.PublishEventResponse{}, nil
}

type fakeBookings struct {
	bookingv1.BookingServiceClient
	last  atomic.Pointer[bookingv1.CreateBookingRequest]
	owned string // satu-satunya booking yang ditemukan GetBooking
}

func (f *fakeBookings) CreateBooking(_ context.Context, in *bookingv1.CreateBookingRequest, _ ...grpc.CallOption) (*bookingv1.CreateBookingResponse, error) {
	f.last.Store(in)
	return &bookingv1.CreateBookingResponse{Booking: &bookingv1.Booking{Id: uuid.NewString(), Status: bookingv1.BookingStatus_BOOKING_STATUS_PENDING_PAYMENT, ExpiresAt: timestamppb.Now()}}, nil
}

func (f *fakeBookings) GetBooking(_ context.Context, in *bookingv1.GetBookingRequest, _ ...grpc.CallOption) (*bookingv1.GetBookingResponse, error) {
	if in.GetBookingId() == f.owned {
		return &bookingv1.GetBookingResponse{Booking: &bookingv1.Booking{Id: f.owned}}, nil
	}
	st, _ := apperr.ToStatus(apperr.NotFound("BOOKING_NOT_FOUND", "Booking tidak ditemukan"))
	return nil, st.Err()
}

func (f *fakeBookings) ListSeatStates(context.Context, *bookingv1.ListSeatStatesRequest, ...grpc.CallOption) (*bookingv1.ListSeatStatesResponse, error) {
	return &bookingv1.ListSeatStatesResponse{Seats: []*bookingv1.SeatState{{SeatId: "k2", Status: bookingv1.SeatStatus_SEAT_STATUS_SOLD, Version: 4}}}, nil
}

type fakePayments struct {
	paymentv1.PaymentServiceClient
}

// GetPayment tidak pernah menjawab, seperti service payment yang mati.
func (fakePayments) GetPayment(ctx context.Context, _ *paymentv1.GetPaymentRequest, _ ...grpc.CallOption) (*paymentv1.GetPaymentResponse, error) {
	<-ctx.Done()
	return nil, status.FromContextError(ctx.Err()).Err()
}

func (fakePayments) HandleNotification(context.Context, *paymentv1.HandleNotificationRequest, ...grpc.CallOption) (*paymentv1.HandleNotificationResponse, error) {
	st, _ := apperr.ToStatus(apperr.Forbidden("INVALID_SIGNATURE", "Tanda tangan tidak cocok"))
	return nil, st.Err()
}

type world struct {
	srv      *httptest.Server
	api      *API
	pool     *pgxpool.Pool
	events   *fakeEvents
	bookings *fakeBookings
}

func start(t *testing.T) *world {
	t.Helper()
	t.Parallel()
	w := &world{pool: testkit.Postgres(t, migrations.Files), events: &fakeEvents{}, bookings: &fakeBookings{}}
	rdb := testkit.Redis(t)
	w.api = New(Deps{
		Users: users.NewStore(w.pool), Sessions: auth.NewSessions("rahasia-untuk-uji-saja-1234567890", rdb),
		Limiter: ratelimit.New(rdb), Events: w.events, Bookings: w.bookings, Payments: fakePayments{},
		Hub: NewHub("tiket.example.test"), TrustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")},
		InternalToken: "token-internal-untuk-uji-123",
	})
	w.srv = httptest.NewServer(w.api.Routes())
	t.Cleanup(w.srv.Close)
	return w
}

type call struct {
	method, path, body, cookie, ip string
	headers                        map[string]string
}

type answer struct {
	code   int
	body   string
	header http.Header
	cookie *http.Cookie
}

func (a answer) reason() string {
	var e errorBody
	_ = json.Unmarshal([]byte(a.body), &e)
	return e.Error.Code
}

func (w *world) do(t *testing.T, c call) answer {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), c.method, w.srv.URL+c.path, strings.NewReader(c.body))
	if err != nil {
		t.Fatal(err)
	}
	if c.body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.ip == "" {
		c.ip = randomIP() // supaya test tidak saling menghabiskan jatah
	}
	req.Header.Set("X-Forwarded-For", c.ip)
	if c.cookie != "" {
		req.Header.Set("Cookie", auth.CookieName+"="+c.cookie)
	}
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	out := answer{code: res.StatusCode, body: string(body), header: res.Header}
	for _, ck := range res.Cookies() {
		if ck.Name == auth.CookieName {
			out.cookie = ck
		}
	}
	return out
}

func randomIP() string {
	id := uuid.New()
	return fmt.Sprintf("203.%d.%d.%d", id[0], id[1], id[2])
}

func login(email string) string {
	return fmt.Sprintf(`{"email":%q,"password":%q}`, email, password)
}

func (w *world) signUp(t *testing.T) (email, token string) {
	t.Helper()
	email = uuid.NewString() + "@example.test"
	a := w.do(t, call{method: "POST", path: "/v1/auth/register", body: login(email)})
	if a.code != http.StatusCreated || a.cookie == nil {
		t.Fatalf("daftar: %d %s", a.code, a.body)
	}
	return email, a.cookie.Value
}

func (w *world) makeAdmin(t *testing.T, email string) {
	t.Helper()
	if _, err := w.pool.Exec(t.Context(), `UPDATE users SET role = 'admin' WHERE email = $1`, email); err != nil {
		t.Fatal(err)
	}
}

func TestHakAksesSemuaRute(t *testing.T) {
	w := start(t)
	_, buyerToken := w.signUp(t)
	id := uuid.NewString()
	for _, c := range []struct {
		method, path string
		adminOnly    bool
	}{
		{"POST", "/v1/events/" + id + "/queue", false},
		{"DELETE", "/v1/events/" + id + "/queue", false},
		{"GET", "/v1/bookings", false},
		{"POST", "/v1/bookings", false},
		{"GET", "/v1/bookings/" + id, false},
		{"DELETE", "/v1/bookings/" + id, false},
		{"GET", "/v1/bookings/" + id + "/payment", false},
		{"GET", "/v1/bookings/" + id + "/tickets", false},
		{"POST", "/v1/mock-payments/" + id, false},
		{"GET", "/v1/admin/events", true},
		{"POST", "/v1/admin/events", true},
		{"POST", "/v1/admin/events/" + id + "/publish", true},
		{"GET", "/v1/admin/events/" + id + "/stats", true},
	} {
		for _, token := range []string{"", "palsu.palsu.palsu"} {
			if a := w.do(t, call{method: c.method, path: c.path, cookie: token}); a.code != http.StatusUnauthorized {
				t.Errorf("%s %s tanpa sesi sah: %d", c.method, c.path, a.code)
			}
		}
		if c.adminOnly {
			if a := w.do(t, call{method: c.method, path: c.path, cookie: buyerToken}); a.code != http.StatusForbidden {
				t.Errorf("%s %s oleh pembeli: %d", c.method, c.path, a.code)
			}
		}
	}
	// Rute internal tidak ada di port publik.
	if a := w.do(t, call{method: "POST", path: "/internal/simulations/setup", body: `{"buyers":1}`}); a.code != http.StatusNotFound {
		t.Errorf("rute internal terbuka: %d", a.code)
	}
}

func TestAdmin(t *testing.T) {
	w := start(t)
	email, token := w.signUp(t)
	w.makeAdmin(t, email) // token lama masih berperan buyer, tetapi database yang menentukan
	if a := w.do(t, call{method: "GET", path: "/v1/admin/events", cookie: token}); a.code != http.StatusOK || !w.events.includeDrafts.Load() {
		t.Fatalf("admin: %d %s", a.code, a.body)
	}
	if a := w.do(t, call{method: "GET", path: "/v1/events", cookie: token}); a.code != http.StatusOK || w.events.includeDrafts.Load() {
		t.Fatal("katalog umum memuat rancangan")
	}
	if a := w.do(t, call{method: "GET", path: "/v1/events?include_drafts=true"}); a.code != http.StatusOK || w.events.includeDrafts.Load() {
		t.Fatal("pengunjung bisa meminta rancangan")
	}
	a := w.do(t, call{method: "POST", path: "/v1/auth/login", body: login(email)})
	adminToken := a.cookie.Value
	if _, err := w.pool.Exec(t.Context(), `UPDATE users SET role = 'buyer' WHERE email = $1`, email); err != nil {
		t.Fatal(err)
	}
	if a := w.do(t, call{method: "GET", path: "/v1/admin/events", cookie: adminToken}); a.code != http.StatusForbidden {
		t.Fatalf("admin yang dicabut haknya masih bisa masuk: %d", a.code)
	}
}

func TestLoginDanLogout(t *testing.T) {
	w := start(t)
	email, _ := w.signUp(t)

	for name, body := range map[string]string{
		"password salah":  fmt.Sprintf(`{"email":%q,"password":"salah sekali ini"}`, email),
		"email tidak ada": login("tidak-ada@example.test"),
		"email rusak":     login("' OR 1=1 --"),
	} {
		if a := w.do(t, call{method: "POST", path: "/v1/auth/login", body: body}); a.code != http.StatusUnauthorized || a.reason() != "INVALID_CREDENTIALS" || a.cookie != nil {
			t.Errorf("%s: %d %s", name, a.code, a.body)
		}
	}
	a := w.do(t, call{method: "POST", path: "/v1/auth/login", body: login(strings.ToUpper(email))})
	if a.code != http.StatusOK || strings.Contains(a.body, "hash") {
		t.Fatalf("login: %d %s", a.code, a.body)
	}
	if c := a.cookie; !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.Domain != "" {
		t.Fatalf("cookie tidak aman: %+v", c)
	}
	token := a.cookie.Value
	if a := w.do(t, call{method: "GET", path: "/v1/me", cookie: token}); a.code != http.StatusOK || !strings.Contains(a.body, email) {
		t.Fatalf("me: %d %s", a.code, a.body)
	}
	if a := w.do(t, call{method: "POST", path: "/v1/auth/logout", cookie: token}); a.code != http.StatusNoContent || a.cookie.MaxAge >= 0 {
		t.Fatalf("logout: %d", a.code)
	}
	if a := w.do(t, call{method: "GET", path: "/v1/me", cookie: token}); a.code != http.StatusOK || a.body != "null" {
		t.Fatalf("token curian masih dikenali setelah logout: %d %s", a.code, a.body)
	}
	if a := w.do(t, call{method: "GET", path: "/v1/bookings", cookie: token}); a.code != http.StatusUnauthorized {
		t.Fatalf("token curian masih berlaku setelah logout: %d", a.code)
	}
	if a := w.do(t, call{method: "POST", path: "/v1/auth/register", body: login(strings.ToUpper(email))}); a.code != http.StatusConflict {
		t.Fatalf("email dobel: %d", a.code)
	}
	if a := w.do(t, call{method: "POST", path: "/v1/auth/register", body: `{"email":"x@example.test","password":"password123"}`}); a.reason() != "WEAK_PASSWORD" {
		t.Fatalf("password lemah: %s", a.body)
	}
	if a := w.do(t, call{method: "POST", path: "/v1/auth/register", body: fmt.Sprintf(`{"email":"x@example.test","password":%q,"role":"admin"}`, password)}); a.code != http.StatusBadRequest {
		t.Fatalf("role dari pengguna diterima: %d", a.code)
	}
}

func TestIdentitasBookingDariSesi(t *testing.T) {
	w := start(t)
	email, token := w.signUp(t)
	key := map[string]string{"Idempotency-Key": uuid.NewString()}
	ok := fmt.Sprintf(`{"event_id":%q,"seat_ids":[%q]}`, uuid.NewString(), uuid.NewString())

	if a := w.do(t, call{method: "POST", path: "/v1/bookings", cookie: token, body: ok}); a.reason() != "INVALID_IDEMPOTENCY_KEY" {
		t.Errorf("tanpa kunci: %s", a.body)
	}
	if a := w.do(t, call{method: "POST", path: "/v1/bookings", cookie: token, headers: key, body: `{"event_id":"a","seat_ids":[],"user_id":"orang-lain"}`}); a.code != http.StatusBadRequest {
		t.Errorf("user_id dari isi request diterima: %d", a.code)
	}
	if a := w.do(t, call{method: "POST", path: "/v1/bookings", cookie: token, headers: key, body: ok}); a.code != http.StatusCreated {
		t.Fatalf("booking: %d %s", a.code, a.body)
	}
	if got := w.bookings.last.Load(); got.GetContactEmail() != email || got.GetUserId() == "" {
		t.Errorf("identitas yang diteruskan: %+v", got)
	}
	if a := w.do(t, call{method: "GET", path: "/v1/bookings/" + uuid.NewString() + "/payment", cookie: token}); a.code != http.StatusNotFound {
		t.Errorf("tagihan booking orang lain: %d", a.code)
	}
}

func TestIsiRequest(t *testing.T) {
	w := start(t)
	for name, c := range map[string]struct {
		call
		want int
	}{
		"bukan json":      {call{body: "email=a", headers: map[string]string{"Content-Type": "text/plain"}}, http.StatusUnsupportedMediaType},
		"json rusak":      {call{body: `{"email":`}, http.StatusBadRequest},
		"dua objek":       {call{body: `{"email":"a","password":"b"}{"x":1}`}, http.StatusBadRequest},
		"terlalu besar":   {call{body: `{"email":"` + strings.Repeat("a", 20<<10) + `"}`}, http.StatusRequestEntityTooLarge},
		"tipe data salah": {call{body: `{"email":{"$ne":null},"password":"x"}`}, http.StatusBadRequest},
	} {
		c.method, c.path = "POST", "/v1/auth/login"
		if a := w.do(t, c.call); a.code != c.want {
			t.Errorf("%s: %d %s, seharusnya %d", name, a.code, a.body, c.want)
		}
	}
}

func TestPermintaanLintasSitus(t *testing.T) {
	w := start(t)
	_, token := w.signUp(t)
	for name, headers := range map[string]map[string]string{
		"sec-fetch-site": {"Sec-Fetch-Site": "cross-site"},
		"origin lain":    {"Origin": "https://jahat.example"},
	} {
		if a := w.do(t, call{method: "POST", path: "/v1/auth/logout", cookie: token, headers: headers}); a.code != http.StatusForbidden || a.reason() != "CROSS_ORIGIN" {
			t.Errorf("%s: %d %s", name, a.code, a.body)
		}
	}
	a := w.do(t, call{method: "GET", path: "/v1/events", headers: map[string]string{"Origin": "https://jahat.example"}})
	if a.header.Get("Access-Control-Allow-Origin") != "" {
		t.Error("situs lain diizinkan membaca jawaban")
	}
	if a := w.do(t, call{method: "POST", path: "/v1/auth/logout", cookie: token, headers: map[string]string{"Sec-Fetch-Site": "same-origin"}}); a.code != http.StatusNoContent {
		t.Errorf("situs sendiri: %d", a.code)
	}
}

func TestErrorInternalTidakBocor(t *testing.T) {
	w := start(t)
	a := w.do(t, call{method: "GET", path: "/v1/events/" + uuid.NewString()})
	if a.code != http.StatusInternalServerError || strings.Contains(a.body, "10.0.0.5") || a.reason() != "INTERNAL" {
		t.Fatalf("%d %s", a.code, a.body)
	}
	for k, want := range map[string]string{"X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY", "Cache-Control": "no-store"} {
		if a.header.Get(k) != want {
			t.Errorf("header %s = %q", k, a.header.Get(k))
		}
	}
	if a := w.do(t, call{method: "GET", path: "/v1/tidak-ada"}); a.code != http.StatusNotFound || a.reason() != "NOT_FOUND" {
		t.Errorf("alamat asing: %d %s", a.code, a.body)
	}
	if a := w.do(t, call{method: "POST", path: "/v1/webhooks/midtrans", body: `{}`}); a.code != http.StatusForbidden {
		t.Errorf("webhook palsu: %d", a.code)
	}
}

func TestAlamatRusak(t *testing.T) {
	w := start(t)
	_, token := w.signUp(t)
	for _, bad := range []string{"%00", "%ff", "%0a", "%C3%A9", "a%20b", "%1b"} {
		for _, path := range []string{"/v1/events/", "/v1/tickets/", "/v1/bookings/"} {
			a := w.do(t, call{method: "GET", path: path + bad, cookie: token})
			if a.code != http.StatusNotFound || a.reason() != "NOT_FOUND" {
				t.Errorf("%s%s: %d %s", path, bad, a.code, a.body)
			}
		}
	}
}

func TestBatasLaju(t *testing.T) {
	w := start(t)
	ip := randomIP()
	try := func(headers map[string]string) answer {
		return w.do(t, call{method: "POST", path: "/v1/auth/login", body: `{"email":"rusak","password":"x"}`, ip: ip, headers: headers})
	}
	for i := range 10 {
		if a := try(nil); a.code != http.StatusUnauthorized {
			t.Fatalf("percobaan %d: %d", i+1, a.code)
		}
	}
	if a := try(nil); a.code != http.StatusTooManyRequests || a.header.Get("Retry-After") == "" {
		t.Fatalf("percobaan ke-11: %d", a.code)
	}
	// Alamat yang dipalsukan pengguna ada di sebelah kiri; yang dipakai adalah tambahan proxy kita.
	if a := try(map[string]string{"X-Forwarded-For": "198.51.100.7, " + ip}); a.code != http.StatusTooManyRequests {
		t.Fatalf("batas dilewati dengan memalsukan X-Forwarded-For: %d", a.code)
	}

	// Tebakan ke satu akun dari banyak alamat juga dihentikan.
	target := uuid.NewString() + "@example.test"
	codes := map[int]int{}
	for range 22 {
		codes[w.do(t, call{method: "POST", path: "/v1/auth/login", body: login(target)}).code]++
	}
	if codes[http.StatusUnauthorized] != 20 || codes[http.StatusTooManyRequests] != 2 {
		t.Fatalf("batas per akun: %v", codes)
	}
}

func TestClientIP(t *testing.T) {
	a := &API{Deps: Deps{TrustedProxies: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}}}
	for _, c := range []struct{ remote, forwarded, want string }{
		{"10.0.0.2:1", "198.51.100.1", "198.51.100.1"},
		{"10.0.0.2:1", "1.1.1.1, 198.51.100.1", "198.51.100.1"},
		{"198.51.100.9:1", "1.1.1.1", "198.51.100.9"}, // bukan proxy kita: header diabaikan
		{"10.0.0.2:1", "", "10.0.0.2"},
		{"10.0.0.2:1", "ngawur", "10.0.0.2"},
		{"10.0.0.2:1", "2001:db8:1:2:3:4:5:6", "2001:db8:1:2::/64"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		if c.forwarded != "" {
			r.Header.Set("X-Forwarded-For", c.forwarded)
		}
		if got := a.clientIP(r); got != c.want {
			t.Errorf("%s lewat %q: %s, seharusnya %s", c.remote, c.forwarded, got, c.want)
		}
	}
}

func TestPetaKursi(t *testing.T) {
	w := start(t)
	a := w.do(t, call{method: "GET", path: "/v1/events/" + uuid.NewString() + "/seats"})
	var seats []seatJSON
	if err := json.Unmarshal([]byte(a.body), &seats); err != nil || len(seats) != 2 {
		t.Fatalf("%d %s", a.code, a.body)
	}
	if seats[0].Status != "available" || seats[1].Status != "sold" || seats[1].Version != 4 {
		t.Fatalf("penggabungan salah: %+v", seats)
	}
}

func TestWebSocket(t *testing.T) {
	w := start(t)
	event := uuid.NewString()
	url := "ws" + strings.TrimPrefix(w.srv.URL, "http") + "/ws?event_id=" + event
	dial := func(origin string) (*websocket.Conn, *http.Response, error) {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		return websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {origin}}})
	}
	if _, res, err := dial("https://jahat.example"); err == nil || res.StatusCode != http.StatusForbidden {
		t.Fatalf("situs lain bisa menyambung: %v", err)
	}
	conn, _, err := dial("https://tiket.example.test")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	w.api.Hub.Broadcast(uuid.NewString(), []byte(`"konser lain"`))
	w.api.Hub.Broadcast(event, []byte(`"halo"`))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, msg, err := conn.Read(ctx); err != nil || string(msg) != `"halo"` {
		t.Fatalf("pesan %q (%v)", msg, err)
	}

	_ = conn.Close(websocket.StatusNormalClosure, "")
	testkit.Eventually(t, 5*time.Second, "sambungan dibersihkan", func() bool {
		w.api.Hub.mu.RLock()
		defer w.api.Hub.mu.RUnlock()
		return w.api.Hub.total == 0 && len(w.api.Hub.rooms) == 0 && len(w.api.Hub.perIP) == 0
	})
}

func TestWebSocketKlienLambatDanBatas(t *testing.T) {
	h := NewHub("")
	kicked := false
	slow := &client{send: make(chan []byte, 1), kick: func() { kicked = true }}
	if !h.join("e", "ip", slow) {
		t.Fatal("ditolak")
	}
	h.Broadcast("e", nil)
	h.Broadcast("e", nil)
	if !kicked {
		t.Error("klien lambat menahan yang lain")
	}
	for range maxSocketsPerIP - 1 {
		h.join("e", "ip", &client{})
	}
	if h.join("e", "ip", &client{}) {
		t.Error("batas per alamat IP dilewati")
	}
	if !h.join("e", "ip-lain", &client{}) {
		t.Error("alamat lain ikut ditolak")
	}
}

func TestPersiapanSimulasi(t *testing.T) {
	w := start(t)
	internal := httptest.NewServer(w.api.InternalRoutes())
	defer internal.Close()
	post := func(token string) *http.Response {
		req, _ := http.NewRequestWithContext(t.Context(), "POST", internal.URL+"/internal/simulations/setup", strings.NewReader(`{"buyers":25}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(internalTokenHeader, token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if res := post("salah"); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("token salah: %d", res.StatusCode)
	}
	res := post("token-internal-untuk-uji-123")
	var out struct {
		EventID  string   `json:"event_id"`
		Sessions []string `json:"sessions"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || len(out.Sessions) != 25 || out.EventID == "" {
		t.Fatalf("%d %+v (%v)", res.StatusCode, out, err)
	}
	if a := w.do(t, call{method: "GET", path: "/v1/me", cookie: out.Sessions[0]}); a.code != http.StatusOK || !strings.Contains(a.body, "simulated") {
		t.Fatalf("sesi virtual: %d %s", a.code, a.body)
	}
	if a := w.do(t, call{method: "GET", path: "/v1/admin/events", cookie: out.Sessions[0]}); a.code != http.StatusForbidden {
		t.Fatalf("pembeli virtual masuk admin: %d", a.code)
	}
	if a := w.do(t, call{method: "POST", path: "/v1/simulations", body: `{"buyers":100}`}); a.reason() != "SIMULATION_DISABLED" {
		t.Fatalf("simulasi mati: %s", a.body)
	}
}

func TestPaymentMati(t *testing.T) {
	w := start(t)
	_, cookie := w.signUp(t)
	w.bookings.owned = uuid.NewString()

	start := time.Now()
	a := w.do(t, call{method: "GET", path: "/v1/bookings/" + w.bookings.owned + "/payment", cookie: cookie})
	if a.code != http.StatusServiceUnavailable || a.reason() != "PAYMENT_UNAVAILABLE" {
		t.Errorf("payment mati: %d %s", a.code, a.body)
	}
	if took := time.Since(start); took > 4*time.Second {
		t.Errorf("halaman booking menunggu %s", took)
	}
}

func TestRedisMati(t *testing.T) {
	w := start(t)
	_, cookie := w.signUp(t)

	// Menerima sambungan tetapi tidak pernah menjawab, seperti Redis yang macet.
	silent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	rdb := redis.NewClient(&redis.Options{Addr: silent.Addr().String(), ContextTimeoutEnabled: true})
	defer rdb.Close()
	deps := w.api.Deps
	deps.Limiter, deps.Sessions = ratelimit.New(rdb), auth.NewSessions("rahasia-untuk-uji-saja-1234567890", rdb)
	w.api = New(deps)
	w.srv = httptest.NewServer(w.api.Routes())
	defer w.srv.Close()

	for _, c := range []struct {
		call
		want int
	}{
		{call{method: "GET", path: "/v1/events"}, http.StatusOK},
		{call{method: "GET", path: "/v1/events", cookie: cookie}, http.StatusOK},
		{call{method: "GET", path: "/v1/bookings", cookie: cookie}, http.StatusServiceUnavailable},
		{call{method: "POST", path: "/v1/auth/login", body: `{"email":"a@example.test","password":"apa saja"}`}, http.StatusServiceUnavailable},
	} {
		start := time.Now()
		if got := w.do(t, c.call); got.code != c.want {
			t.Errorf("%s %s: %d, seharusnya %d", c.method, c.path, got.code, c.want)
		}
		if took := time.Since(start); took > 4*time.Second {
			t.Errorf("%s %s menunggu Redis selama %s", c.method, c.path, took)
		}
	}
}
