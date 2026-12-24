package mailer

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"embed"
	"encoding/base64"
	"fmt"
	"html/template"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strings"
	texttemplate "text/template"
	"time"

	"github.com/skip2/go-qrcode"

	"tickketz/pkg/events"
)

//go:embed templates
var files embed.FS

//go:embed logo.png
var logo []byte

var (
	wib = time.FixedZone("WIB", 7*3600)

	months = [...]string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}

	funcs = map[string]any{"waktu": formatTime}

	htmlTemplates = template.Must(template.New("").Funcs(funcs).ParseFS(files, "templates/*.html"))
	textTemplates = texttemplate.Must(texttemplate.New("").Funcs(funcs).ParseFS(files, "templates/*.txt"))
)

func formatTime(t time.Time) string {
	t = t.In(wib)
	return fmt.Sprintf("%d %s %d pukul %02d.%02d WIB", t.Day(), months[t.Month()-1], t.Year(), t.Hour(), t.Minute())
}

type Config struct {
	Addr      string
	Username  string
	Password  string
	From      string
	PublicURL string
}

type Mailer struct {
	cfg  Config
	from *mail.Address
	host string
}

func New(cfg Config) (*Mailer, error) {
	from, err := mail.ParseAddress(cfg.From)
	if err != nil {
		return nil, fmt.Errorf("MAIL_FROM tidak valid: %w", err)
	}
	host, _, err := net.SplitHostPort(cfg.Addr)
	if err != nil {
		return nil, fmt.Errorf("SMTP_ADDR tidak valid: %w", err)
	}
	cfg.PublicURL = strings.TrimRight(cfg.PublicURL, "/")
	return &Mailer{cfg: cfg, from: from, host: host}, nil
}

type image struct {
	cid  string
	data []byte
}

type ticketView struct {
	Seat, Code, URL, CID string
}

func (m *Mailer) SendTickets(ctx context.Context, to string, paid events.BookingPaid) error {
	view := struct {
		Title, Venue string
		StartsAt     time.Time
		Tickets      []ticketView
	}{paid.EventTitle, paid.Venue, paid.StartsAt, nil}

	var images []image
	for i, t := range paid.Tickets {
		link := m.cfg.PublicURL + "/tickets/" + t.Code
		png, err := qrcode.Encode(link, qrcode.Medium, 320)
		if err != nil {
			return fmt.Errorf("membuat QR: %w", err)
		}
		cid := fmt.Sprintf("tiket-%d@tickketz", i+1)
		images = append(images, image{cid, png})
		view.Tickets = append(view.Tickets, ticketView{Seat: t.SeatLabel, Code: t.Code, URL: link, CID: cid})
	}
	return m.send(ctx, to, "Tiket kamu: "+paid.EventTitle, "ticket", view, images)
}

func (m *Mailer) SendRefundNotice(ctx context.Context, to string, refund events.RefundRequired) error {
	return m.send(ctx, to, "Dana kamu dikembalikan: "+refund.EventTitle, "refund", refund, nil)
}

func (m *Mailer) send(ctx context.Context, to, subject, name string, data any, images []image) error {
	msg, err := m.compose(to, subject, name, data, images)
	if err != nil {
		return err
	}
	return m.deliver(ctx, to, msg)
}

func (m *Mailer) compose(to, subject, name string, data any, images []image) ([]byte, error) {
	var buf bytes.Buffer
	related := multipart.NewWriter(&buf)
	fmt.Fprintf(&buf, "From: %s\r\n", m.from.String())
	fmt.Fprintf(&buf, "To: %s\r\n", (&mail.Address{Address: to}).String())
	fmt.Fprintf(&buf, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", subject)) // juga menetralkan baris baru
	fmt.Fprintf(&buf, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	fmt.Fprintf(&buf, "Message-ID: <%s@tickketz>\r\n", rand.Text())
	fmt.Fprintf(&buf, "MIME-Version: 1.0\r\n")
	fmt.Fprintf(&buf, "Content-Type: multipart/related; boundary=%q\r\n\r\n", related.Boundary())

	var alt bytes.Buffer
	alternative := multipart.NewWriter(&alt)
	for _, part := range []struct {
		contentType string
		render      func(io.Writer) error
	}{
		{"text/plain; charset=utf-8", func(w io.Writer) error { return textTemplates.ExecuteTemplate(w, name+".txt", data) }},
		{"text/html; charset=utf-8", func(w io.Writer) error { return htmlTemplates.ExecuteTemplate(w, name+".html", data) }},
	} {
		w, err := alternative.CreatePart(textproto.MIMEHeader{
			"Content-Type": {part.contentType}, "Content-Transfer-Encoding": {"quoted-printable"},
		})
		if err != nil {
			return nil, err
		}
		qp := quotedprintable.NewWriter(w)
		if err := part.render(qp); err != nil {
			return nil, fmt.Errorf("menyusun email: %w", err)
		}
		if err := qp.Close(); err != nil {
			return nil, err
		}
	}
	if err := alternative.Close(); err != nil {
		return nil, err
	}

	w, err := related.CreatePart(textproto.MIMEHeader{
		"Content-Type": {fmt.Sprintf("multipart/alternative; boundary=%q", alternative.Boundary())},
	})
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(alt.Bytes()); err != nil {
		return nil, err
	}
	for _, img := range append(images, image{"logo@tickketz", logo}) {
		w, err := related.CreatePart(textproto.MIMEHeader{
			"Content-Type": {"image/png"}, "Content-Transfer-Encoding": {"base64"},
			"Content-Id": {"<" + img.cid + ">"}, "Content-Disposition": {"inline"},
		})
		if err != nil {
			return nil, err
		}
		encoded := base64.StdEncoding.EncodeToString(img.data)
		for len(encoded) > 0 {
			n := min(len(encoded), 76)
			if _, err := io.WriteString(w, encoded[:n]+"\r\n"); err != nil {
				return nil, err
			}
			encoded = encoded[n:]
		}
	}
	if err := related.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (m *Mailer) deliver(ctx context.Context, to string, msg []byte) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", m.cfg.Addr)
	if err != nil {
		return fmt.Errorf("menghubungi smtp: %w", err)
	}
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		_ = conn.Close()
		return err
	}
	c, err := smtp.NewClient(conn, m.host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("membuka smtp: %w", err)
	}
	defer c.Close()
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: m.host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("starttls: %w", err)
		}
	}
	if m.cfg.Username != "" {
		// PlainAuth menolak mengirim password lewat koneksi yang tidak terenkripsi.
		if err := c.Auth(smtp.PlainAuth("", m.cfg.Username, m.cfg.Password, m.host)); err != nil {
			return fmt.Errorf("login smtp: %w", err)
		}
	}
	if err := c.Mail(m.from.Address); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}
