# 0002. Kabar antar-service lewat outbox dan inbox

Status: diterima

## Masalah

Service perlu mengubah datanya dan mengabari service lain. Kalau keduanya dilakukan terpisah, proses yang mati di
tengah meninggalkan pesanan tanpa tagihan, atau tagihan tanpa pesanan.

## Keputusan

Pesan ditulis ke tabel `outbox` dalam transaksi yang sama dengan perubahan datanya. Pekerja terpisah mengirimnya ke
NATS JetStream. Penerima mencatat id pesan di tabel `inbox` dalam transaksi yang sama dengan pekerjaannya, jadi pesan
yang datang dua kali hanya berpengaruh sekali. Pesan yang gagal 10 kali dipindahkan ke `dead_letters`.

## Akibat

- Service boleh mati kapan saja. Pesannya terkirim saat ia hidup lagi.
- Ada jeda kecil antara kejadian dan kabarnya. Halaman pesanan menampilkan "Menyiapkan pembayaran" untuk itu.
- Email dikirim sedikitnya sekali. Pada kejadian langka orang bisa menerima email yang sama dua kali.
