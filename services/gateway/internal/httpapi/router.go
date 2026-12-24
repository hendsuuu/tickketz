package httpapi

import (
	"net/http"
	"net/netip"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	bookingv1 "tickketz/gen/booking/v1"
	eventv1 "tickketz/gen/event/v1"
	paymentv1 "tickketz/gen/payment/v1"
	"tickketz/services/gateway/internal/auth"
	"tickketz/services/gateway/internal/ratelimit"
	"tickketz/services/gateway/internal/users"
)

type Deps struct {
	Users          *users.Store
	Sessions       *auth.Sessions
	Limiter        *ratelimit.Limiter
	Events         eventv1.EventServiceClient
	Bookings       bookingv1.BookingServiceClient
	Payments       paymentv1.PaymentServiceClient
	Hub            *Hub
	TrustedProxies []netip.Prefix
	SimulatorURL   string // kosong berarti simulasi dimatikan
	InternalToken  string
}

type API struct {
	Deps
	layouts *layoutCache
}

func New(d Deps) *API { return &API{Deps: d, layouts: newLayoutCache()} }

// Routes memaksa setiap rute menyebutkan hak akses dan batas lajunya.
func (a *API) Routes() http.Handler {
	mux := http.NewServeMux()
	handle := func(route string, need access, rule ratelimit.Rule, h http.HandlerFunc) {
		mux.Handle(route, a.guard(route, need, rule, h))
	}

	handle("POST /v1/auth/register", public, limitAuth, a.register)
	handle("POST /v1/auth/login", public, limitAuth, a.login)
	handle("POST /v1/auth/logout", public, limitWrite, a.logout)
	handle("GET /v1/me", public, limitRead, a.me)

	handle("GET /v1/events", public, limitRead, a.listEvents)
	handle("GET /v1/events/{id}", public, limitRead, a.getEvent)
	handle("GET /v1/events/{id}/seats", public, limitRead, a.listSeats)
	handle("POST /v1/events/{id}/queue", buyer, limitWrite, a.joinQueue)
	handle("DELETE /v1/events/{id}/queue", buyer, limitWrite, a.leaveQueue)

	handle("GET /v1/bookings", buyer, limitRead, a.listBookings)
	handle("POST /v1/bookings", buyer, limitHold, a.createBooking)
	handle("GET /v1/bookings/{id}", buyer, limitRead, a.getBooking)
	handle("DELETE /v1/bookings/{id}", buyer, limitWrite, a.cancelBooking)
	handle("GET /v1/bookings/{id}/payment", buyer, limitRead, a.getPayment)
	handle("GET /v1/bookings/{id}/tickets", buyer, limitRead, a.listTickets)
	handle("GET /v1/tickets/{code}", public, limitRead, a.getTicket)

	handle("POST /v1/mock-payments/{id}", buyer, limitWrite, a.completeMockPayment)
	handle("POST /v1/webhooks/midtrans", public, limitWebhook, a.midtransWebhook)

	handle("GET /v1/admin/events", admin, limitRead, a.adminListEvents)
	handle("POST /v1/admin/events", admin, limitWrite, a.adminCreateEvent)
	handle("POST /v1/admin/events/{id}/publish", admin, limitWrite, a.adminPublishEvent)
	handle("GET /v1/admin/events/{id}/stats", admin, limitRead, a.adminStats)

	handle("POST /v1/simulations", public, limitSimulate, a.startSimulation)
	handle("GET /v1/simulations/current", public, limitRead, a.currentSimulation)

	mux.HandleFunc("GET /ws", a.serveSocket)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, http.StatusNotFound, "NOT_FOUND", "Alamat tidak ditemukan")
	})

	csrf := http.NewCrossOriginProtection()
	csrf.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, http.StatusForbidden, "CROSS_ORIGIN", "Permintaan dari situs lain ditolak")
	}))
	traced := otelhttp.NewHandler(csrf.Handler(mux), "http",
		otelhttp.WithPublicEndpointFn(func(*http.Request) bool { return true }),
		otelhttp.WithFilter(func(r *http.Request) bool { return r.URL.Path != "/ws" }))
	return securityHeaders(traced)
}
