#!/bin/sh
# Satu database dan satu pengguna per service. Password yang bocor dari satu service
# tidak membuka data service lain.
set -eu

create() {
	psql -v ON_ERROR_STOP=1 -v db="$1_db" -v role="$1_svc" -v password="$2" --username postgres <<-'SQL'
		CREATE ROLE :"role" LOGIN PASSWORD :'password' NOSUPERUSER NOCREATEDB NOCREATEROLE;
		CREATE DATABASE :"db" OWNER :"role";
		REVOKE ALL ON DATABASE :"db" FROM PUBLIC;
	SQL
}

create event "$EVENT_DB_PASSWORD"
create booking "$BOOKING_DB_PASSWORD"
create payment "$PAYMENT_DB_PASSWORD"
create notification "$NOTIFICATION_DB_PASSWORD"
create gateway "$GATEWAY_DB_PASSWORD"
psql -v ON_ERROR_STOP=1 --username postgres -c "REVOKE CONNECT ON DATABASE postgres FROM PUBLIC"
