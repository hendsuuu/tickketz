# Keamanan

Dokumen ini memetakan pengaman di Tick Ketz ke [OWASP Top 10:2025](https://owasp.org/Top10/2025/),
menyebut di mana kodenya, dan mencatat apa yang belum ada.

## Batas kepercayaan

```mermaid
flowchart LR
  B[Browser] -->|HTTPS| C[Caddy]
  subgraph publik [jaringan public]
    C --> W[web]
    C --> G[gateway]
    W --> G
  end
  subgraph dalam [jaringan internal, tanpa internet]
    G -->|gRPC + token| S[event, booking, payment]
    S <--> N[(NATS)]
    S --> P[(PostgreSQL)]
    G --> R[(Redis)]
    N --> M[notification]
  end
```

Browser hanya bisa mencapai Caddy. Semua yang datang dari browser dianggap tidak bisa dipercaya sampai
diperiksa gateway, dan service di belakangnya memeriksa lagi aturan miliknya sendiri.

## Peta OWASP Top 10:2025

### A01 Broken access control

- Setiap rute mendaftarkan tingkat aksesnya di satu tempat, [router.go](../services/gateway/internal/httpapi/router.go).
  Test mencoba setiap rute sebagai pengunjung, pembeli, pembeli virtual, dan admin.
- Pemilik pesanan selalu diambil dari sesi, tidak pernah dari isi request. Query di `booking` menyertakan `user_id`,
  jadi pesanan milik orang lain dijawab 404, sama seperti pesanan yang tidak ada.
- Peran admin dibaca ulang dari database di setiap permintaan. Mencabut peran berlaku saat itu juga.
- CSRF ditolak dengan `http.CrossOriginProtection` ditambah cookie `SameSite=Lax`. WebSocket memeriksa `Origin`.
- SSRF: tidak ada alamat tujuan yang berasal dari pengguna. Semua alamat keluar datang dari konfigurasi.
- Redirect setelah login hanya menerima path di situs ini ([safe.ts](../web/src/lib/safe.ts)).

### A02 Security misconfiguration

- Container berjalan tanpa hak istimewa, dengan sistem berkas hanya-baca dan `no-new-privileges`.
  Image Go memakai distroless tanpa shell dan tanpa root.
- Hanya Caddy yang membuka port ke jaringan. Mailpit, Jaeger, Prometheus, dan Grafana hanya terbuka di `127.0.0.1`.
- Tidak ada password bawaan. `docker compose` menolak menyala bila rahasia belum diisi, dan
  `scripts/init-env` mengisinya dengan nilai acak.
- Header: CSP dengan nonce baru setiap halaman, `X-Frame-Options`, `nosniff`, `Referrer-Policy`, dan HSTS saat HTTPS.
- Metrik, health check, dan rute internal berada di port lain yang tidak diteruskan Caddy.

### A03 Software supply chain failures

- `go.sum` dan `package-lock.json` mengunci isi setiap pustaka. CI menjalankan `go mod verify`, `govulncheck`, dan `npm audit`.
- GitHub Actions dikunci ke commit. Dependabot mengusulkan pembaruan setiap minggu.
- Seluruh backend memakai 22 pustaka langsung. Password, JWT, dan UUID memakai pustaka yang umum dipakai, bukan buatan sendiri.

### A04 Cryptographic failures

- Password disimpan sebagai bcrypt dengan cost 12.
- Sesi adalah JWT HS256 di cookie `__Host-session` yang `HttpOnly`, `Secure`, dan berlaku 2 jam. Algoritma, penerbit,
  tujuan, dan masa berlaku diperiksa. `JWT_SECRET` yang terlalu pendek ditolak saat program menyala.
- Kode tiket dibuat `crypto/rand` dengan sedikitnya 128 bit acak, jadi tidak bisa ditebak.
- Token internal dan tanda tangan webhook dibandingkan dengan waktu tetap.

### A05 Injection

- Semua query memakai parameter. Tidak ada SQL yang disusun dari teks pengguna.
- React meng-escape semua teks, dan CSP menolak skrip tanpa nonce bila ada yang lolos.
- Isi email memakai `html/template`, dan alamat penerima diperiksa sehingga header email tidak bisa disisipi.
- Alamat URL yang memuat karakter kontrol atau UTF-8 rusak dijawab 404 sebelum sampai ke service mana pun.

### A06 Insecure design

- Kursi dijaga oleh kunci baris dan constraint di PostgreSQL, bukan oleh pemeriksaan di aplikasi saja.
- Antrean, batas kursi per akun, dan rate limit membatasi bot. Giliran memilih kursi habis dalam 2 menit.
- Pembayaran yang datang setelah kursi dilepas dikembalikan otomatis, tidak ditelan diam-diam.
- Halaman bayar tiruan hanya aktif bila `PAYMENT_PROVIDER=mock`.

### A07 Authentication failures

- Percobaan login dibatasi 10 kali per menit per alamat IP dan 20 kali per 15 menit per akun.
- Pesan gagal login sama untuk email yang tidak terdaftar maupun password salah, dan lama jawabannya disamakan.
- Password minimal 10 karakter, dan password yang umum ditolak. Logout mematikan sesi di server.

### A08 Software or data integrity failures

- Webhook Midtrans diperiksa tanda tangannya (SHA-512) dan nominalnya sebelum mengubah apa pun.
- Pesan antar-service disimpan lewat outbox dan disaring lewat inbox, jadi pesan yang sama tidak diproses dua kali.
- Pembayaran dan pemesanan aman diulang karena memakai `Idempotency-Key`.

### A09 Security logging and alerting failures

- Login gagal, akses admin ditolak, webhook palsu, dan setiap tindakan admin masuk ke log bersama `trace_id`.
- Log tidak memuat email, password, cookie, atau token.
- Prometheus memberi peringatan bila service mati, pesan tertahan, pesan gagal diproses, atau penahanan kursi melambat.

### A10 Mishandling of exceptional conditions

- Setiap panggilan punya batas waktu, dan setiap isi request dibatasi 64 KB di Caddy.
- Error internal dijawab dengan pesan umum dan `trace_id`. Rinciannya hanya ada di log.
- Bila Redis mati, login dan pemesanan ditolak, sedangkan halaman yang hanya membaca tetap jalan.
- Panic di satu permintaan atau satu pesan tidak menjatuhkan service.

## Cara diuji

- `make test` menjalankan test hak akses, sesi, CSRF, rate limit, dan input rusak.
- `make lint` menjalankan `gosec`, `staticcheck`, dan `govulncheck`.
- Situs yang menyala diserang dengan skrip: JWT palsu, SQL injection, XSS, CSRF, path traversal, rute internal,
  98 isi request rusak, dan tebak password dengan `X-Forwarded-For` palsu. Serangan ini menemukan dua bug, yaitu
  byte nol dan UTF-8 rusak di URL yang dijawab 500. Keduanya sudah diperbaiki dan punya test.

## Yang belum ada

Ini wajar untuk proyek portofolio, tetapi perlu ditutup sebelum dipakai menjual tiket sungguhan.

- **Verifikasi email.** Orang bisa mendaftar dengan alamat yang bukan miliknya. Wajib ada sebelum memakai SMTP sungguhan.
- **Pendaftaran membuka email mana yang sudah terpakai.** Hanya ditahan oleh rate limit.
- **Login dua langkah untuk admin.**
- **Lupa password.**
- **Akun bisa dikunci orang lain** selama 15 menit dengan sengaja salah menebak password 20 kali.
- **TLS antar-service.** Lalu lintas di jaringan internal Docker tidak dienkripsi, hanya dijaga token dan isolasi jaringan.
- **Caddy berjalan sebagai root** di dalam containernya, dengan semua hak istimewa dicabut kecuali membuka port 80 dan 443.
- **Midtrans** baru diuji melawan server tiruan, belum dengan akun sandbox sungguhan.
- **Uji penetrasi oleh orang lain.** Semua pemeriksaan di atas dilakukan pembuatnya sendiri.
