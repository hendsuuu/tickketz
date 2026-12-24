package mailer

import (
	"bufio"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"strings"
	"testing"
	"time"

	"tickketz/pkg/events"
)

// smtpServer adalah server SMTP kecil yang menerima satu surat.
func smtpServer(t *testing.T) (addr string, got <-chan string) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lis.Close() })
	out := make(chan string, 1)
	go func() {
		conn, err := lis.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		say := func(s string) { _, _ = io.WriteString(conn, s+"\r\n") }
		say("220 uji")
		var log strings.Builder
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			log.WriteString(line)
			switch {
			case strings.HasPrefix(line, "DATA"):
				say("354 silakan")
				for {
					line, err := r.ReadString('\n')
					if err != nil || line == ".\r\n" {
						break
					}
					log.WriteString(line)
				}
				say("250 ok")
				out <- log.String()
			case strings.HasPrefix(line, "QUIT"):
				say("221 dadah")
				return
			default:
				say("250 ok")
			}
		}
	}()
	return lis.Addr().String(), out
}

func TestSendTickets(t *testing.T) {
	addr, got := smtpServer(t)
	m, err := New(Config{Addr: addr, From: "Tick Ketz <tiket@tickketz.example>", PublicURL: "https://tickketz.example/"})
	if err != nil {
		t.Fatal(err)
	}
	err = m.SendTickets(t.Context(), "pembeli@example.test", events.BookingPaid{
		EventTitle: "Riuh <script>\r\nBcc: korban@example.test", Venue: "Aula",
		StartsAt: time.Date(2027, 1, 31, 12, 0, 0, 0, time.UTC),
		Tickets:  []events.Ticket{{Code: "KODESATU", SeatLabel: "A-1"}, {Code: "KODEDUA", SeatLabel: "A-2"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	session := <-got
	if !strings.Contains(session, "RCPT TO:<pembeli@example.test>") || strings.Count(session, "RCPT TO") != 1 {
		t.Fatalf("penerima salah:\n%.300s", session)
	}
	raw := session[strings.Index(session, "From:"):]
	msg, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if msg.Header.Get("Bcc") != "" {
		t.Fatal("judul konser menyisipkan header")
	}
	subject, _ := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if !strings.HasPrefix(subject, "Tiket kamu: Riuh") {
		t.Fatalf("subjek %q", subject)
	}

	_, params, _ := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	related := multipart.NewReader(msg.Body, params["boundary"])
	first, err := related.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	_, params, _ = mime.ParseMediaType(first.Header.Get("Content-Type"))
	alternative := multipart.NewReader(first, params["boundary"])
	var bodies []string
	for {
		p, err := alternative.NextPart()
		if err != nil {
			break
		}
		b, _ := io.ReadAll(p)
		bodies = append(bodies, string(b))
	}
	if len(bodies) != 2 || !strings.Contains(bodies[0], "https://tickketz.example/tickets/KODESATU") ||
		!strings.Contains(bodies[0], "31 Januari 2027 pukul 19.00 WIB") {
		t.Fatalf("isi teks salah: %q", bodies)
	}
	if strings.Contains(bodies[1], "<script>") || !strings.Contains(bodies[1], "cid:tiket-2@tickketz") {
		t.Fatalf("isi HTML salah: %s", bodies[1])
	}
	images := 0
	for {
		p, err := related.NextPart()
		if err != nil {
			break
		}
		if p.Header.Get("Content-Type") == "image/png" {
			images++
		}
	}
	if images != 3 || !strings.Contains(bodies[1], "cid:logo@tickketz") {
		t.Fatalf("%d gambar, seharusnya dua QR dan satu logo", images)
	}
}

func TestConfigSalah(t *testing.T) {
	if _, err := New(Config{Addr: "localhost:25", From: "bukan alamat"}); err == nil {
		t.Error("alamat pengirim salah diterima")
	}
	if _, err := New(Config{Addr: "tanpa-port", From: "a@b.test"}); err == nil {
		t.Error("alamat server salah diterima")
	}
}
