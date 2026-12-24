# 0001. Kursi ditahan di PostgreSQL, bukan di Redis

Status: diterima

## Masalah

Dua orang menekan kursi yang sama dalam milidetik yang sama. Hanya satu yang boleh menang, dan hasilnya tidak
boleh hilang saat ada proses yang mati.

## Pilihan

1. Kunci dengan TTL di Redis, lalu tulis ke PostgreSQL setelah dibayar.
2. Kunci baris di PostgreSQL, di dalam transaksi yang juga membuat pesanan.

## Keputusan

Pilihan kedua. Baris kursi dikunci dengan urutan tetap, jadi tidak ada deadlock. Status kursi, pesanan, dan pesan
untuk service lain tersimpan dalam satu transaksi: semuanya jadi atau semuanya batal.

Redis tetap dipakai untuk antrean. Bila antreannya hilang, orang hanya perlu antre lagi. Bila status kursi yang
hilang, tiket terjual ganda.

## Akibat

- Semua yang berebut masuk ke satu database, jadi jumlah orang yang memilih kursi dibatasi antrean (`QUEUE_CAPACITY`).
- Kursi yang tidak dibayar dilepas oleh pekerja berkala, bukan oleh TTL.
