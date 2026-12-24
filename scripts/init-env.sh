#!/bin/sh
# Membuat .env dari .env.example dan mengisi setiap rahasia dengan nilai acak.
set -eu
cd "$(dirname "$0")/.."

if [ -e .env ]; then
	echo ".env sudah ada, tidak diubah." >&2
	exit 1
fi

umask 077
while IFS= read -r line || [ -n "$line" ]; do
	case "$line" in
	MIDTRANS_SERVER_KEY=) printf '%s\n' "$line" ;;
	*_SECRET= | *_TOKEN= | *_PASSWORD=) printf '%sw%s\n' "$line" "$(od -An -N24 -tx1 /dev/urandom | tr -d ' \n')" ;;
	*) printf '%s\n' "$line" ;;
	esac
done <.env.example >.env

echo "Berkas .env dibuat. Password admin ada di baris ADMIN_PASSWORD."
