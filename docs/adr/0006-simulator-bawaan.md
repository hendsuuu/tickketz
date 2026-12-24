# 0006. Simulator bawaan sebagai alat uji beban

Status: diterima

## Masalah

Rencana awalnya memakai k6. Namun halaman demo juga butuh pembeli virtual, sehingga skenario yang sama akan ditulis
dua kali, dalam dua bahasa.

## Keputusan

Satu simulator dalam Go, dipakai halaman `/simulasi` dan `make load`. Pembelinya memakai REST publik seperti browser:
antre, memilih kursi acak, membayar, gagal, atau pergi. Setiap simulasi memakai konser baru.

## Akibat

- Angkanya diukur dari dalam jaringan Docker, jadi tidak termasuk waktu tempuh internet.
- Penghitung "terjual ganda" punya test sendiri melawan server yang sengaja menjual ganda, dan
  `make ganda` menanyakan hal yang sama langsung ke database.
