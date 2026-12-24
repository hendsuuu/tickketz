# Tick Ketz

[![ci](https://github.com/hendsuuu/tickketz/actions/workflows/ci.yml/badge.svg)](https://github.com/hendsuuu/tickketz/actions/workflows/ci.yml)

![Satu tiket Tick Ketz duduk di satu kursi](docs/gambar/sampul.jpg)

Situs rebutan tiket konser, dibuat dengan microservices Go dan Next.js sebagai proyek portofolio. Ribuan orang bisa
menekan kursi yang sama pada detik yang sama, dan kursi itu tetap hanya terjual sekali, walau ada service yang mati di
tengah jalan. Konser, tiket, dan pembayarannya tiruan.

![Beranda](docs/gambar/beranda.jpg)

| Halaman konser | Peta kursi |
| --- | --- |
| ![Halaman konser](docs/gambar/konser.jpg) | ![Peta kursi](docs/gambar/kursi.jpg) |
| **Tiket** | **Simulasi 1.000 pembeli** |
| ![Tiket dengan kode QR](docs/gambar/tiket.jpg) | ![Simulasi](docs/gambar/simulasi.jpg) |

**Isi:** [Fitur](#fitur) · [Menjalankan](#menjalankan) · [Teknologi](#teknologi) · [Cara kerja](#cara-kerja) ·
[Mencegah kursi terjual dua kali](#mencegah-kursi-terjual-dua-kali) · [Hasil uji](#hasil-uji) ·
[Pengujian](#pengujian) · [Keamanan](#keamanan) · [Memasang di server](#memasang-di-server) ·
[Susunan folder](#susunan-folder)

## Fitur

**Pembeli**

- Mencari konser menurut judul, kota, atau tempat.
- Mengantre. Posisinya tidak hilang saat halaman dimuat ulang.
- Memilih kursi di peta yang berubah langsung saat orang lain mengambil atau melepas kursi.
- Membayar sebelum hitung mundurnya habis. Lewat dari itu, kursinya dijual lagi.
- Menerima tiket dengan kode QR di situs dan lewat email.

**Penyelenggara**

- Membuat konser, mengatur bagian dan harga kursi, lalu menerbitkannya.
- Melihat penjualan, pendapatan, dan jumlah kursi ganda, yang harus selalu 0.

**Siapa saja**

- Menjalankan sampai 1.000 pembeli virtual di `/simulasi` dan menonton kursinya habis.

## Menjalankan

Yang dibutuhkan hanya [Docker](https://www.docker.com/products/docker-desktop/) dan sekitar 3 GB memori kosong.

**1. Ambil kodenya**

```sh
git clone https://github.com/hendsuuu/tickketz.git
cd tickketz
```

**2. Buat `.env` berisi rahasia acak**

Windows:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/init-env.ps1
```

Linux atau macOS:

```sh
sh scripts/init-env.sh
```

**3. Nyalakan**

```sh
docker compose up -d --build
```

Yang pertama kali memakan beberapa menit karena semua image dibuat di komputermu. Setelah selesai, buka
**http://localhost:8088**. Enam konser contoh sudah tersedia.

### Yang bisa dicoba

1. Buka `/simulasi`, pilih 1.000, lalu tekan **Jalankan simulasi**. Tidak perlu akun.
2. Buat akun dengan email apa saja, misalnya `saya@contoh.com`, lalu beli tiket. Di halaman bayar tiruan, coba juga
   **Bayar gagal** untuk melihat kursinya dilepas.
3. Buka http://localhost:8025. Semua email tiket ditampung di sana, tidak ada yang benar-benar terkirim.
4. Masuk memakai `ADMIN_EMAIL` dan `ADMIN_PASSWORD` dari `.env` untuk membuka menu **Kelola**.

### Semua alamat

| Alamat | Isi |
| --- | --- |
| http://localhost:8088 | Situsnya |
| http://localhost:8025 | Mailpit, penampung email |
| http://localhost:16686 | Jaeger, menelusuri satu pembelian melewati semua service |
| http://localhost:3001 | Grafana. Pengguna `admin`, password di `.env` baris `GRAFANA_PASSWORD` |
| http://localhost:9090 | Prometheus |

### Mematikan

`docker compose down` mematikan semuanya dan menyimpan datanya. `docker compose down -v` juga menghapus datanya.

### Bila ada masalah

| Masalah | Jalan keluar |
| --- | --- |
| Port sudah dipakai | Ganti `HTTP_PORT` di `.env`, dan samakan angkanya di `PUBLIC_URL` |
| Tidak bisa masuk di Safari | Safari menolak cookie aman di `http://localhost`. Isi `SITE_ADDRESS=localhost` dan `PUBLIC_URL=https://localhost:8443` di `.env`, jalankan `docker compose up -d`, lalu buka https://localhost:8443. Peringatan sertifikatnya wajar, karena Caddy membuatnya sendiri |
| Simulasi ditolak | Dibatasi 5 kali per 10 menit untuk setiap alamat IP |
| Ada service yang tidak menyala | `docker compose ps` menunjukkan yang mana, `docker compose logs <nama>` menunjukkan sebabnya |

## Teknologi

| Bagian | Yang dipakai |
| --- | --- |
| Backend | Go 1.27, gRPC, REST, WebSocket |
| Pesan antar-service | NATS JetStream |
| Data | PostgreSQL 17, satu database per service. Redis untuk antrean dan rate limit |
| Frontend | Next.js 16, React 19, TypeScript, Tailwind CSS 4, TanStack Query |
| Pemantauan | OpenTelemetry, Jaeger, Prometheus, Grafana |
| Menjalankan | Docker Compose, Caddy, GitHub Actions |

## Cara kerja

```mermaid
flowchart LR
  B[Browser] --> C[Caddy]
  C --> W[web<br/>Next.js]
  C -->|/api, /ws| G[gateway]
  W --> G
  G -->|gRPC| E[event]
  G -->|gRPC| K[booking]
  G -->|gRPC| P[payment]
  G --- R[(Redis<br/>antrean, rate limit)]
  K --- R
  E & K & P <--> N{{NATS JetStream}}
  N --> M[notification]
  N -->|kursi berubah| G
  E --- D1[(event_db)]
  K --- D2[(booking_db)]
  P --- D3[(payment_db)]
  M --- D4[(notification_db)]
```

| Service | Tugas |
| --- | --- |
| [`gateway`](services/gateway) | Akun, sesi, hak akses, rate limit, REST, dan WebSocket |
| [`event`](services/event) | Konser, denah, dan harga |
| [`booking`](services/booking) | Antrean, penahanan kursi, pesanan, dan tiket |
| [`payment`](services/payment) | Tagihan, webhook, dan pengembalian uang. Bawaannya memakai pembayaran tiruan |
| [`notification`](services/notification) | Email tiket dan kabar pengembalian uang |
| [`simulator`](services/simulator) | Pembeli virtual untuk halaman demo dan uji beban |

Gateway bertanya ke service lewat gRPC. Service di belakangnya tidak saling memanggil, hanya saling mengabari lewat
NATS, jadi satu service yang mati tidak ikut menghentikan yang lain.

Satu pembelian berjalan seperti ini:

```mermaid
sequenceDiagram
  participant O as Pembeli
  participant G as gateway
  participant K as booking
  participant P as payment
  participant M as notification
  O->>G: masuk antrean
  G->>K: JoinQueue
  K-->>O: giliranmu
  O->>G: tahan kursi A-1, A-2
  G->>K: CreateBooking
  Note over K: satu transaksi: kunci baris kursi,<br/>buat pesanan, tulis outbox
  K-->>O: terkunci 5 menit
  K--)P: booking.created
  O->>P: bayar
  P--)K: payment.succeeded
  alt pesanan masih berlaku
    K--)M: booking.paid
    M-->>O: email tiket
  else kursi sudah dilepas
    K--)P: booking.refund_required
    P-->>O: uang kembali
  end
```

## Mencegah kursi terjual dua kali

| Yang bisa salah | Penanganannya | Kode |
| --- | --- | --- |
| Dua orang mengambil kursi yang sama bersamaan | Baris kursi dikunci di PostgreSQL dalam satu transaksi. Yang kalah cepat ditolak | [hold_seats.go](services/booking/internal/adapter/postgres/hold_seats.go) |
| Dua orang mengambil beberapa kursi yang saling tumpang tindih | Kursi selalu dikunci dengan urutan yang sama, jadi tidak ada yang saling menunggu tanpa akhir | [hold_seats.go](services/booking/internal/adapter/postgres/hold_seats.go) |
| Tombol diklik dua kali, atau permintaan dikirim ulang | `Idempotency-Key` mengembalikan pesanan yang sama | [hold_seats.go](services/booking/internal/adapter/postgres/hold_seats.go) |
| Service mati setelah menyimpan data, sebelum mengirim pesan | Pesan disimpan bersama datanya, lalu dikirim sampai berhasil | [outbox.go](pkg/outbox/outbox.go) |
| Pesan yang sama datang dua kali | ID pesan dicatat bersama perubahannya, dan yang kedua diabaikan | [inbox.go](pkg/inbox/inbox.go) |
| Uang datang setelah kursi dilepas | Kursinya tidak diambil dari pemilik barunya. Uangnya dikembalikan otomatis | [mark_paid.go](services/booking/internal/adapter/postgres/mark_paid.go) |
| Orang menyerobot antrean | Urutan dan giliran diatur skrip Lua yang berjalan utuh di Redis | [join.lua](services/booking/internal/adapter/redisqueue/lua/join.lua), [admit.lua](services/booking/internal/adapter/redisqueue/lua/admit.lua) |
| Kabar kursi sampai ke browser dengan urutan terbalik | Setiap kursi punya nomor versi, dan kabar yang lebih lama diabaikan | [merge.ts](web/src/features/seats/merge.ts) |

Alasan di balik keputusan besar ditulis singkat di [docs/adr](docs/adr):

- [Kursi ditahan di PostgreSQL, bukan di Redis](docs/adr/0001-kursi-di-postgresql.md)
- [Kabar antar-service lewat outbox dan inbox](docs/adr/0002-outbox-dan-inbox.md)
- [Saga tanpa koordinator](docs/adr/0003-saga-tanpa-koordinator.md)
- [Lima service, padahal satu aplikasi cukup](docs/adr/0004-lima-service.md), termasuk alasan semuanya di satu repo
- [NATS JetStream, bukan Kafka](docs/adr/0005-nats-jetstream.md)
- [Simulator bawaan sebagai alat uji beban](docs/adr/0006-simulator-bawaan.md)
- [Frontend dan API di satu alamat](docs/adr/0007-satu-alamat.md)

## Hasil uji

1.000 pembeli virtual berebut 100 kursi lewat REST yang sama dengan browser. Diukur di satu laptop 12 thread, dengan
seluruh sistem berjalan di Docker.

| Yang diuji | Target | Hasil |
| --- | --- | --- |
| Kursi terjual ganda | 0 | 0 |
| Menahan kursi, p95 | di bawah 300 ms | 10 sampai 33 ms. Satu putaran mencapai 473 ms karena seluruh sistem tersendat 0,7 detik |
| Perubahan kursi sampai ke layar orang lain | di bawah 1 detik | 8 sampai 108 ms |
| Kursi yang tidak dibayar dilepas | paling lambat 10 detik | di bawah 2 detik |
| `booking` dimatikan paksa saat 400 orang berebut | tidak ada pesanan hilang | 0 pembeli gagal, setiap pesanan lunas punya tepat satu pembayaran |
| `payment` mati 60 detik | penahanan kursi tetap jalan | kursi tetap bisa ditahan, tagihan muncul 1 detik setelah pulih |
| Redis mati atau macet | katalog tetap bisa dibuka | terbuka dalam 1 detik, login ditolak sampai pulih |

## Pengujian

Situsnya cukup dengan Docker, tetapi test butuh Go 1.27 dan Node 22. `make test` juga butuh compiler C untuk
pendeteksi race.

| Perintah | Isi |
| --- | --- |
| `make test` | Test unit dan integrasi dengan pendeteksi race, melawan PostgreSQL, Redis, dan NATS asli |
| `make test-web` | Typecheck, lint, dan test frontend |
| `make e2e` | Beli tiket sampai emailnya masuk, melawan situs yang menyala |
| `make load` | 1.000 pembeli berebut 100 kursi |
| `make ganda` | Bertanya langsung ke database apakah ada kursi milik dua orang |
| `make lint` | gofmt, vet, staticcheck, gosec, dan govulncheck |

Test uang telat dilewati bila batas bayarnya lebih dari 45 detik. Untuk ikut mengujinya, isi `HOLD_FOR=15s` di `.env`,
lalu jalankan `docker compose up -d booking`.

<details>
<summary>Tanpa <code>make</code>, di PowerShell</summary>

```powershell
docker compose -f compose.test.yml up -d --wait
```

```powershell
$env:TEST_DATABASE_URL='postgres://postgres:test@127.0.0.1:55433/postgres'; $env:TEST_REDIS_ADDR='127.0.0.1:56392'; $env:REQUIRE_INTEGRATION='1'; go test ./pkg/... ./services/...
```

```powershell
docker compose -f compose.test.yml down
```

```powershell
go run ./e2e/beban -pembeli 1000
```

</details>

## Keamanan

Pengamannya dipetakan satu per satu ke OWASP Top 10:2025 di [docs/keamanan.md](docs/keamanan.md), lengkap dengan letak
kodenya. Di antaranya hak akses setiap rute di satu tempat, Content-Security-Policy dengan nonce, sesi di cookie
`HttpOnly`, penangkal CSRF, rate limit, dan container tanpa hak istimewa.

Dokumen yang sama mencatat yang **belum ada**. Yang paling penting: alamat email pendaftar belum diverifikasi, dan
Midtrans baru diuji melawan server tiruan. Baca bagian itu sebelum memakainya untuk menjual tiket sungguhan.

## Memasang di server

1. Isi `.env`: `SITE_ADDRESS=tiket.contoh.com`, `PUBLIC_URL=https://tiket.contoh.com`, `HTTP_PORT=80`, `HTTPS_PORT=443`.
   Caddy mengurus sertifikatnya sendiri.
2. Untuk email sungguhan, isi `SMTP_ADDR`, `SMTP_USERNAME`, `SMTP_PASSWORD`, dan `MAIL_FROM`.
3. Untuk mencoba sandbox Midtrans, isi `PAYMENT_PROVIDER=midtrans` dan `MIDTRANS_SERVER_KEY`, lalu arahkan notifikasinya
   ke `https://tiket.contoh.com/api/v1/webhooks/midtrans`.

## Susunan folder

```
services/        satu folder per service
  booking/
    cmd/         titik masuk program
    migrations/  skema database
    internal/
      domain/    aturan bisnis, tanpa database dan jaringan
      app/       langkah-langkah satu permintaan
      adapter/   PostgreSQL, Redis, gRPC, dan NATS
pkg/             kode yang dipakai semua service, termasuk outbox dan inbox
proto/           kontrak gRPC
gen/             kode yang dibuat dari proto/
web/             Next.js
e2e/             test alur lengkap dan uji beban
deploy/          Caddy, PostgreSQL, NATS, Prometheus, Grafana
docs/            keputusan arsitektur, keamanan, dan gambar
scripts/         pembuat .env dan pemeriksa kursi ganda
```

## Kredit

Fotonya dari Wikimedia Commons. Semuanya CC0, kecuali foto candi (CC BY 2.0, Arian Zwegers). Nama setiap fotografer dan
tautan ke aslinya ada di halaman `/kredit` dan di [photos.ts](web/src/lib/photos.ts). Ikonnya
[Lucide](https://lucide.dev), dan hurufnya [Plus Jakarta Sans](https://github.com/tokotype/PlusJakartaSans).
