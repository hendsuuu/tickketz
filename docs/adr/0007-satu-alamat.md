# 0007. Frontend dan API di satu alamat

Status: diterima

## Keputusan

Caddy menyajikan Next.js, `/api`, dan `/ws` dari alamat yang sama. Dengan begitu cookie sesi bisa memakai awalan
`__Host-` dan `SameSite=Lax`, CORS tidak perlu dibuka, dan JavaScript tidak pernah memegang token.

## Akibat

Cookie `Secure` di `http://localhost` diterima Chrome, Edge, dan Firefox, tetapi ditolak Safari. Pengguna Safari
perlu menjalankan situsnya lewat HTTPS, caranya ada di README.
