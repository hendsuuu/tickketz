# Semua perintah harian. Di Windows tanpa make, perintah aslinya ada di README.
TEST_ENV = TEST_DATABASE_URL=postgres://postgres:test@127.0.0.1:55433/postgres TEST_REDIS_ADDR=127.0.0.1:56392 REQUIRE_INTEGRATION=1

.PHONY: up down reset logs test test-web e2e load ganda lint proto

up: .env
	docker compose up -d --build

.env:
	sh scripts/init-env.sh

down:
	docker compose down

# Semua data ikut terhapus.
reset:
	docker compose down -v

logs:
	docker compose logs -f --tail=100 gateway event booking payment notification

test:
	docker compose -f compose.test.yml up -d --wait
	$(TEST_ENV) go test -race -count=1 ./pkg/... ./services/... ; status=$$? ; docker compose -f compose.test.yml down ; exit $$status

test-web:
	cd web && npm ci && npm run typecheck && npm run lint && npm test

# Test alur lengkap melawan situs yang sedang menyala.
e2e:
	E2E_API_URL=http://localhost:8088/api E2E_WS_URL=ws://localhost:8088/ws E2E_MAILPIT_URL=http://localhost:8025 go test -count=1 -v ./e2e

# 1.000 pembeli berebut 100 kursi.
load:
	go run ./e2e/beban -pembeli 1000

# Tanya langsung ke database: adakah kursi yang dimiliki dua pesanan lunas?
ganda:
	docker compose exec -T postgres psql -U postgres -d booking_db < scripts/cek-kursi-ganda.sql

lint:
	test -z "$$(gofmt -l pkg services e2e)"
	go vet ./...
	go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
	go run github.com/securego/gosec/v2/cmd/gosec@v2.31.0 -quiet -exclude-dir=gen ./...
	go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...

# Buat ulang kode gRPC di gen/. Butuh protoc-gen-go dan protoc-gen-go-grpc.
proto:
	go run github.com/bufbuild/buf/cmd/buf@v1.76.0 lint
	go run github.com/bufbuild/buf/cmd/buf@v1.76.0 generate
