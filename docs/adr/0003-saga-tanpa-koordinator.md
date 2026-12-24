# 0003. Pembayaran telat dikembalikan, tanpa koordinator pusat

Status: diterima

## Masalah

Batas bayar habis, kursi dilepas dan dibeli orang lain, lalu uang pembeli pertama baru masuk.

## Keputusan

Setiap service bereaksi terhadap kabar dari yang lain. Saat `booking` menerima `payment.succeeded` untuk pesanan yang
sudah hangus, ia menerbitkan `booking.refund_required`, dan `payment` mengembalikan uangnya. Kursi yang sudah
dilepas tidak pernah diambil kembali.

Koordinator pusat tidak dipakai karena alurnya hanya beberapa langkah.

## Akibat

- Urutan kejadian tidak tertulis di satu berkas. Diagramnya ada di README, dan trace di Jaeger memperlihatkan alur nyatanya.
- Bila alurnya bertambah panjang, keputusan ini perlu ditinjau ulang.
