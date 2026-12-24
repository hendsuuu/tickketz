# 0005. NATS JetStream, bukan Kafka

Status: diterima

## Keputusan

Yang dibutuhkan adalah pesan yang tersimpan, pengiriman ulang, dan consumer yang ingat posisinya. NATS JetStream
menyediakan ketiganya dalam satu proses kecil. Kafka baru terasa perlu saat data harus disimpan lama dan dibaca
ulang banyak pihak, dan itu tidak terjadi di sini.

## Akibat

Tidak ada riwayat kejadian jangka panjang. Pesan dihapus setelah 7 hari.
