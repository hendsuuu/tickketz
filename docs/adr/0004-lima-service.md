# 0004. Lima service, padahal satu aplikasi cukup

Status: diterima

## Masalah

Untuk produk seukuran ini, satu aplikasi dengan satu database lebih murah dibuat dan dirawat.

## Keputusan

Tetap lima service, karena tujuan proyek ini memperlihatkan cara menangani masalah sistem terdistribusi: kegagalan
sebagian, pesan dobel, dan konsistensi antar-database. Batasnya mengikuti kepemilikan data, dan setiap service punya
database dengan pengguna sendiri.

Semuanya berada di satu modul Go, supaya perubahan kontrak dan pemakainya masuk dalam satu commit.

## Akibat

- Setiap permintaan lewat minimal dua proses, dan pengujiannya butuh NATS, Redis, serta PostgreSQL.
- Akun pengguna tetap di gateway. Aturannya belum cukup rumit untuk service keenam.
