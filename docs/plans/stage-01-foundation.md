
# ModKitsu Tahap 1: rencana implementasi fondasi

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Tujuan:** satu service contoh berjalan di k3s di balik Envoy, menyimpan data, mengirim event, dan trace-nya terlihat dari request sampai consumer.

**Arsitektur:** monorepo Go dengan satu `go.mod`. Paket `platform/` berisi hal yang dipakai semua service. Service `ping` menjadi template yang disalin untuk sepuluh service berikutnya.

**Spec:** `docs/design.md`

**Belum termasuk:** gRPC, Redis, login, dan frontend. Masing-masing dibuat saat ada pemakai pertamanya.

## Batasan global

- Go 1.27; module `github.com/UnknowUser0/modkitsu`; lisensi AGPL-3.0.
- HTTP memakai `net/http` dan log memakai `log/slog`. Tidak ada framework web, ORM, atau library konfigurasi.
- Dependency yang diizinkan: `pgx` v5.13.0, `goose` v3.30.2, `nats.go` v1.56.0, `google/uuid` v1.6.0, OpenTelemetry v1.48.0, `otelhttp` v0.73.0, `otelslog` v0.21.1, `otelpgx` v0.14.0, dan `testcontainers-go` v0.45.0 untuk test.
- Infrastruktur: k3s v1.37.4, Envoy Gateway v1.10.1, NATS Server 2.15, Helm 4.3, PostgreSQL 18.
- ID memakai UUIDv7. Error HTTP memakai `application/problem+json`. API berada di `/v1`.
- Pengiriman event at-least-once; setelah lima kali gagal, event masuk ke dead-letter.
- Tidak ada secret di repo.

## Fokus tinjauan

Lima kondisi ini paling mungkin merugikan pengguna. Masing-masing punya test di tugas yang disebutkan.

1. Client mengirim ulang `POST` dengan `Idempotency-Key` sama secara bersamaan: hanya satu data dan satu event yang dibuat (Tugas 5).
2. NATS mati saat request masuk: request tetap berhasil dan event terkirim setelah NATS pulih (Tugas 3).
3. Satu event selalu gagal: event itu masuk dead-letter dan event lain tetap diproses (Tugas 3).
4. Deploy terjadi saat request berjalan: request selesai sebelum proses berhenti (Tugas 1).
5. Body terlalu besar, JSON rusak, atau teks berisi karakter NUL: client menerima error 4xx yang jelas, bukan 500 (Tugas 1 dan 5).

## Struktur file

| Path | Tanggung jawab |
| --- | --- |
| `platform/config/` | Membaca environment variable |
| `platform/httpx/` | Server, health check, JSON, problem+json |
| `platform/db/` | Pool PostgreSQL dan migrasi |
| `platform/event/` | Envelope, outbox, relay, consumer |
| `platform/telemetry/` | Trace, metrik, log |
| `services/ping/` | Service contoh dan migrasinya |
| `deploy/compose.yaml` | Dependency lokal |
| `deploy/chart/` | Satu Helm chart untuk semua service |
| `deploy/cluster/` | Envoy Gateway, NATS, PostgreSQL, observability |
| `Dockerfile` | Satu Dockerfile dengan `ARG SERVICE` |
| `.github/workflows/` | `ci.yml` dan `deploy.yml` |

## Tugas 1: konfigurasi dan server HTTP

**File:** buat `go.mod`, `LICENSE`, `.gitignore`, `platform/config/config.go`, `platform/httpx/server.go`, `platform/httpx/json.go`, beserta file `_test.go` masing-masing.

**Menghasilkan:**

```go
type Config struct {
    ServiceName, HTTPAddr, DatabaseURL, NATSURL, OTLPEndpoint string
    ShutdownTimeout time.Duration
}
func Load(service string) (Config, error)

func Run(ctx context.Context, ln net.Listener, h http.Handler, shutdown time.Duration) error
func RegisterHealth(mux *http.ServeMux, ready func(context.Context) error)
func DecodeJSON[T any](w http.ResponseWriter, r *http.Request) (T, bool)
func WriteJSON(w http.ResponseWriter, status int, v any)
func WriteProblem(w http.ResponseWriter, status int, code, detail string)
```

- [ ] **Tulis test config:** tanpa `DATABASE_URL` atau `NATS_URL`, `Load` mengembalikan error yang menyebut semua variabel yang hilang. Default `HTTP_ADDR` adalah `:8080` dan `SHUTDOWN_TIMEOUT` adalah `15s`.
- [ ] **Tulis test `DecodeJSON`** dengan tabel berikut. `DecodeJSON` menulis respons errornya sendiri dan mengembalikan `false`.

```go
{"valid",          `{"message":"hi"}`,          200, ""},
{"malformed",      `{"message":`,               400, "invalid_json"},
{"unknown field",  `{"message":"hi","x":1}`,    400, "invalid_json"},
{"trailing data",  `{"message":"hi"}{}`,        400, "invalid_json"},
{"over 1 MiB",     strings.Repeat("a", 1<<20+1), 413, "body_too_large"},
```

- [ ] **Tulis test shutdown:** mulai request yang tertahan 300 ms, batalkan context, lalu pastikan request itu menerima 200, koneksi baru ditolak, dan `Run` mengembalikan `nil`.
- [ ] **Tulis test health:** `/healthz` selalu 200. `/readyz` mengembalikan 503 jika fungsi `ready` error, tanpa membocorkan isi error.
- [ ] **Jalankan** `go test ./platform/...`. Hasil yang diharapkan: gagal karena fungsi belum ada.
- [ ] **Implementasikan** semua fungsi di atas. `Run` memasang `ReadHeaderTimeout` 5 detik, `ReadTimeout` 15 detik, `WriteTimeout` 30 detik, dan `IdleTimeout` 60 detik.
- [ ] **Jalankan** `go test -race ./platform/...`. Hasil yang diharapkan: `ok`.
- [ ] **Commit:** `feat(platform): add config and http server`

## Tugas 2: database dan migrasi

**File:** buat `platform/db/db.go`, `platform/db/db_test.go`, `platform/testkit/testkit.go`.

**Menghasilkan:**

```go
func Open(ctx context.Context, url string) (*pgxpool.Pool, error)
func Migrate(ctx context.Context, url string, migrations fs.FS) error

// testkit: container dihentikan lewat t.Cleanup.
func Postgres(t *testing.T) string
func NATS(t *testing.T) (url string, stop, start func())
```

- [ ] **Tulis test:** `Migrate` dua kali berturut-turut berhasil, migrasi yang salah mengembalikan error dan tidak meninggalkan tabel setengah jadi, dan `Open` ke alamat mati gagal dalam 5 detik.
- [ ] **Jalankan** `go test ./platform/db/`. Hasil yang diharapkan: gagal karena fungsi belum ada.
- [ ] **Implementasikan** dengan `goose.NewProvider`, image `postgres:18-alpine`, dan `nats:2.15-alpine`. `MaxConns` 10 per proses. `NATS` memakai port host tetap agar URL sama setelah `stop` lalu `start`.
- [ ] **Jalankan ulang.** Hasil yang diharapkan: `ok`.
- [ ] **Commit:** `feat(platform): add postgres pool and migrations`

## Tugas 3: outbox, relay, dan consumer

**File:** buat `platform/event/envelope.go`, `outbox.go`, `consumer.go`, `schema.sql`, dan `event_test.go`.

**Memakai:** `db.Migrate`, `testkit.Postgres`, `testkit.NATS`.

**Menghasilkan:**

```go
type Envelope struct {
    ID         uuid.UUID       `json:"id"`
    Type       string          `json:"type"`
    OccurredAt time.Time       `json:"occurred_at"`
    TraceID    string          `json:"trace_id"`
    Data       json.RawMessage `json:"data"`
}
type Handler func(ctx context.Context, tx pgx.Tx, e Envelope) error

func Connect(url string) (*nats.Conn, jetstream.JetStream, error)
func EnsureStreams(ctx context.Context, js jetstream.JetStream, subjects []string) error
func Enqueue(ctx context.Context, tx pgx.Tx, eventType string, data any) (uuid.UUID, error)
func RunRelay(ctx context.Context, pool *pgxpool.Pool, js jetstream.JetStream) error
func Consume(ctx context.Context, pool *pgxpool.Pool, js jetstream.JetStream, name, subject string, h Handler) error
```

Subject NATS sama dengan `Type`. `schema.sql` berisi tabel `outbox` dan `processed_events` dari spec, dan disalin ke migrasi pertama setiap service.

- [ ] **`TestEnqueueRollsBack`:** `Enqueue` lalu rollback; tabel `outbox` tetap kosong.
- [ ] **`TestRelaySurvivesNATSOutage`:** hentikan NATS, buat tiga event, nyalakan lagi; dalam 15 detik ketiganya diterima tepat sekali oleh handler dan `published_at` terisi.
- [ ] **`TestDuplicateDeliveryIsIgnored`:** kirim envelope dengan ID sama dua kali tanpa `Nats-Msg-Id`; efek handler hanya terjadi sekali.
- [ ] **`TestPoisonEventGoesToDLQ`:** handler selalu gagal untuk event A; setelah lima percobaan A ada di `dlq.<subject>`, sedangkan event B yang dikirim sesudahnya sudah diproses.
- [ ] **`TestHandlerPanicIsRetried`:** panic dihitung sebagai kegagalan dan consumer tetap hidup.
- [ ] **`TestTwoRelaysDoNotDoublePublish`:** jalankan dua relay untuk 500 event; stream berisi 500 pesan.
- [ ] **Jalankan** `go test ./platform/event/`. Hasil yang diharapkan: gagal karena fungsi belum ada.
- [ ] **Implementasikan:**
  - Relay mengambil 100 baris dengan `FOR UPDATE SKIP LOCKED`, mengirim dengan `Nats-Msg-Id` berisi ID event, menunggu ack, lalu mengisi `published_at`. Relay memeriksa tabel setiap 500 ms.
  - Consumer memasukkan ID ke `processed_events` dan menjalankan handler dalam satu transaksi. Ack dikirim setelah commit.
  - Percobaan ulang memakai jeda 1, 5, 15, dan 30 detik. Test boleh memperpendeknya lewat variabel paket.
  - Pesan dikirim ke dead-letter dan mendapat ack JetStream sebelum pesan asli dihentikan.
  - Kolom `traceparent` di `outbox` diteruskan sebagai header NATS.
- [ ] **Jalankan** `go test -race ./platform/event/`. Hasil yang diharapkan: `ok`.
- [ ] **Commit:** `feat(platform): add transactional outbox and idempotent consumer`

## Tugas 4: telemetry

**File:** buat `platform/telemetry/telemetry.go` dan test-nya; ubah `platform/httpx/server.go`, `platform/db/db.go`, dan `platform/event/`.

**Menghasilkan:** `func Setup(ctx context.Context, service, endpoint string) (shutdown func(context.Context) error, err error)`

- [ ] **`TestTraceCrossesOutbox`:** dengan span recorder di memori, satu request HTTP yang memanggil `Enqueue` menghasilkan span HTTP, publish, dan consume dengan `TraceID` yang sama.
- [ ] **`TestSetupWithoutEndpoint`:** endpoint kosong tidak menghasilkan error, dan log tetap keluar ke stdout sebagai JSON.
- [ ] **`TestLogsDoNotLeak`:** log request memuat method, pola route, status, durasi, dan `trace_id`, tetapi tidak memuat query string, header `Authorization`, atau cookie.
- [ ] **Jalankan** test dan pastikan gagal, lalu **implementasikan** dengan `otelhttp`, `otelpgx`, `otelslog`, dan W3C Trace Context.
- [ ] **Tambahkan metrik** `outbox_pending` dan `events_dead_lettered_total`.
- [ ] **Jalankan** `go test -race ./platform/...`. Hasil yang diharapkan: `ok`.
- [ ] **Commit:** `feat(platform): add opentelemetry`

## Tugas 5: service `ping` dan lingkungan lokal

**File:** buat `services/ping/main.go`, `ping.go`, `ping_test.go`, `migrations/00001_init.sql`, `Dockerfile`, `deploy/compose.yaml`, dan `README.md`.

**Skema:** isi `platform/event/schema.sql` ditambah:

```sql
CREATE TABLE pings (
  id               uuid PRIMARY KEY,
  message          text NOT NULL,
  idempotency_key  text UNIQUE,
  created_at       timestamptz NOT NULL DEFAULT now(),
  processed_at     timestamptz
);
```

**Perilaku:**

| Request | Hasil |
| --- | --- |
| `POST /v1/pings` valid | 201, objek ping, event `ping.ping.created.v1` |
| Key sama, isi sama | 200, objek yang sama, tanpa event baru |
| Key sama, isi berbeda | 409, `idempotency_conflict` |
| `message` kosong, lebih dari 200 karakter, atau berisi NUL | 422, `invalid_message` |
| `GET /v1/pings/{id}` | 200, atau 404 `not_found` |
| ID bukan UUID | 404, `not_found` |

- [ ] **Tulis test** untuk setiap baris tabel di atas, dengan PostgreSQL dan NATS asli dari `testkit`.
- [ ] **`TestConcurrentIdempotentPost`:** 20 request bersamaan dengan key sama menghasilkan satu 201, sembilan belas 200, satu baris `pings`, dan satu baris `outbox`.
- [ ] **`TestPingIsProcessed`:** setelah `POST`, `processed_at` terisi dalam 5 detik.
- [ ] **Jalankan** `go test ./services/ping/`. Hasil yang diharapkan: gagal.
- [ ] **Implementasikan** dengan `ON CONFLICT (idempotency_key) DO NOTHING`. Binary punya dua perintah: `ping serve` dan `ping migrate`.
- [ ] **Buat Dockerfile:** build statis, image akhir distroless, user non-root.
- [ ] **Buat Compose:** PostgreSQL, NATS dengan JetStream, dan `grafana/otel-lgtm:0.44.0`. Semua port hanya terikat ke `127.0.0.1`.
- [ ] **Uji manual:** jalankan `docker compose -f deploy/compose.yaml up -d`, migrasi, dan service. Kirim satu `POST`, lalu buka Grafana. Satu trace harus memuat HTTP, PostgreSQL, publish, dan consume.
- [ ] **Commit:** `feat(ping): add reference service`

## Tugas 6: k3s dan Envoy Gateway

**File:** buat `deploy/chart/`, `deploy/values/ping.yaml`, `deploy/cluster/install.sh`, `deploy/cluster/gateway.yaml`, `deploy/cluster/postgres.yaml`, `deploy/cluster/nats-values.yaml`, `deploy/cluster/observability.yaml`, dan `deploy/smoke.sh`.

- [ ] **Tulis `deploy/smoke.sh <base-url>`** lebih dulu. Script membuat ping, menunggu `processed_at` maksimal 10 detik, memeriksa 404, dan keluar dengan kode bukan nol jika salah satu gagal.
- [ ] **Tulis `install.sh`** yang aman dijalankan ulang: k3s dengan `--disable traefik`, Envoy Gateway, NATS JetStream dengan volume 10 GB, CloudNativePG, dan `otel-lgtm`. Versi CloudNativePG dan chart NATS dipin di awal script saat eksekusi.
- [ ] **Buat chart** berisi Deployment, Service, HTTPRoute, PodDisruptionBudget, NetworkPolicy, dan Job migrasi `pre-install,pre-upgrade`.
  - Dua replika, `maxUnavailable: 0`, probe ke `/healthz` dan `/readyz`.
  - Non-root, root filesystem read-only, semua capability dibuang.
  - Request 50m CPU dan 64 Mi RAM; batas RAM 256 Mi.
  - NetworkPolicy hanya mengizinkan masuk dari Envoy, dan keluar ke PostgreSQL, NATS, OTLP, dan DNS.
- [ ] **Buat gateway** dengan batas 300 request per menit per pod Envoy dan timeout 30 detik. Batas per pengguna menyusul bersama Redis di Tahap 2.
- [ ] **Isi secret dari Infisical** ke Secret `ping-env`; jangan simpan hasil export ke disk:

```bash
infisical export --env=dev --path=/ping --format=dotenv \
  | kubectl create secret generic ping-env --from-env-file=/dev/stdin \
      --dry-run=client -o yaml | kubectl apply -f -
```

- [ ] **Validasi:** `helm lint deploy/chart -f deploy/values/ping.yaml` melaporkan `0 chart(s) failed`.
- [ ] **Uji:** port-forward ke Envoy, lalu jalankan `deploy/smoke.sh http://127.0.0.1:8080`. Hasil yang diharapkan: exit code 0.
- [ ] **Uji rollout:** kirim 20 request per detik selama `kubectl rollout restart`; tidak boleh ada respons 5xx.
- [ ] **Tutup akses publik:** firewall VPS hanya membuka SSH sampai domain dan sertifikat origin Cloudflare terpasang. Port API k3s 6443 tidak pernah dibuka ke internet.
- [ ] **Commit:** `feat(deploy): add k3s chart and envoy gateway`

## Tugas 7: CI dan deploy

**File:** buat `.github/workflows/ci.yml`, `.github/workflows/deploy.yml`, `.golangci.yml`, dan `deploy/deploy.sh`.

- [ ] **Buat `ci.yml`** untuk pull request dan push ke `main`:
  - Satu job: `go vet`, `golangci-lint` v2.16.0, `go test -race ./...`, `govulncheck`, dan `helm lint`.
  - `timeout-minutes: 15`, `permissions: contents: read`, dan `concurrency` yang membatalkan run lama pada pull request.
  - Perubahan yang hanya menyentuh `*.md` tidak menjalankan CI.
  - Semua action dipin ke commit SHA.
- [ ] **Tambahkan build image** hanya pada push ke `main`. Image dibuat untuk service yang berubah, atau semua service jika `platform/`, `go.mod`, atau `Dockerfile` berubah. Tag-nya commit SHA dan tujuannya GHCR.
- [ ] **Buat `deploy/deploy.sh <service> <sha>`** yang menjalankan `helm upgrade --install --rollback-on-failure --timeout 5m`, lalu `deploy/smoke.sh`. Jika smoke test gagal, script menjalankan `helm rollback` dan keluar dengan kode bukan nol.
- [ ] **Buat `deploy.yml`** yang hanya bisa dijalankan manual dan memanggil `deploy.sh` di VPS lewat SSH. Host key VPS dipin.
- [ ] **Uji kegagalan CI:** pull request dengan test yang sengaja gagal harus merah.
- [ ] **Uji rollback:** deploy image yang selalu gagal `/readyz`; versi lama harus tetap melayani request.
- [ ] **Commit:** `ci: add checks, image build, and manual deploy`

## Tahap 1 selesai jika

- [ ] `go test -race ./...` lolos di CI.
- [ ] `deploy/smoke.sh` lolos lewat Envoy di k3s.
- [ ] Satu trace memperlihatkan HTTP, PostgreSQL, NATS, dan consumer.
- [ ] Rollout tidak menghasilkan 5xx, dan rollback berhasil diuji.
- [ ] Service baru dapat dibuat dengan menyalin `services/ping` dan satu file values.

Backup PostgreSQL belum dibuat karena tahap ini hanya menyimpan data uji. Backup dan uji restore wajib selesai di Tahap 2, sebelum akun pengguna pertama disimpan.
