
# ModKitsu: dokumen desain platform

## Ringkasan

ModKitsu adalah platform open source untuk menemukan, menerbitkan, dan mengunduh konten Minecraft: Java Edition. Pada roadmap, ModKitsu menjadi tempat bermain bersama: server terhubung tanpa buka port, dan pemain masuk dengan satu klik.

Penggunanya internasional: pemain, kreator mod, pembuat modpack, dan pemilik server. Antarmuka web berbahasa Inggris.

**Target 6 bulan setelah rilis:** 50 kreator aktif, 300 proyek, 5.000 pengguna bulanan.

### Di luar cakupan

- Hosting server game
- Penjualan mod
- Game selain Minecraft: Java Edition
- Launcher dan relay pada rilis pertama (keduanya ada di roadmap)

### Aturan konten

ModKitsu hanya memuat konten game. Konten seksual, kampanye politik atau ideologi dari pihak mana pun, ujaran kebencian, dan malware dilarang. Yang dinilai adalah isi file dan halaman proyek, bukan identitas pengunggahnya.

## Pendekatan

ModKitsu dibangun sendiri dengan arsitektur microservices penuh.

| Pendekatan | Kelebihan | Kekurangan | Keputusan |
| --- | --- | --- | --- |
| Microservices sendiri | Tiap service bisa di-scale terpisah; kontrol penuh | Operasional paling berat | **Dipilih** |
| Satu backend modular | Paling cepat dan murah dioperasikan | Scaling per bagian terbatas | Tidak dipilih |
| Fork Modrinth | Banyak fitur langsung tersedia | Mewarisi kode besar dan lisensi copyleft | Tidak dipilih |

### Batas agar tetap bisa dikelola

- Service tidak dipecah lagi dari daftar di bagian Arsitektur tanpa bukti beban nyata.
- Service mesh, event sourcing, dan multi-region tidak dibuat pada rilis pertama.
- Semua service Go memakai satu monorepo dan satu template service.

### Lisensi

Platform memakai AGPLv3. SDK dan spesifikasi API memakai MIT. Nama, logo, dan maskot ModKitsu tidak termasuk dalam lisensi kode.

## Fitur, peran, dan alur

Semua fitur web tersedia sejak rilis pertama.

| Area | Fitur |
| --- | --- |
| Akun | Login GitHub, Discord, Google, GitLab, Microsoft, Modrinth, dan Steam, foto profil, 2FA, sesi, API token |
| Proyek | Mod, plugin Paper dan Spigot, modpack, resource pack, datapack; versi, dependency, changelog, galeri |
| Penemuan | Pencarian, filter versi dan loader, proyek serupa |
| Komunitas | Follow, koleksi, komentar, notifikasi |
| Tim | Anggota, hak akses, pembagian pendapatan |
| Keamanan | Scan file, laporan, moderasi, banding |
| Kreator | Statistik unduhan dan view, saldo, riwayat pendapatan |
| Developer | API publik, OpenAPI, SDK |

### Hak akses

| Peran | Hak |
| --- | --- |
| Guest | Mencari dan mengunduh |
| User | Follow, membuat koleksi, komentar, melapor |
| Creator | Mengelola proyek dan timnya |
| Moderator | Meninjau, menyembunyikan, memutuskan laporan |
| Admin | Mengelola peran, tarif bagi hasil, daftar loader, versi Minecraft, kategori dan disclosure, tema musim, dan sistem |

Hak di dalam proyek terpisah dari peran global: `owner`, `maintainer`, `uploader`, dan `viewer`. Moderator tidak boleh memutuskan banding atas keputusannya sendiri.

Sebuah proyek boleh berada di satu organisasi. Anggota organisasi mendapat perannya di semua proyek organisasi itu; peran sendiri di proyek berlaku jika lebih tinggi. Bagi hasil tetap milik tim proyek.

### Alur utama

1. **Pemain:** mencari, memilih versi dan loader, membuka proyek, lalu mengunduh file yang cocok.
2. **Kreator:** login, membuat draft, mengunggah versi, menunggu scan, lalu terbit.
3. **Moderator:** membuka antrean, melihat hasil scan dan perbedaan versi, lalu menyetujui atau menolak dengan alasan.

## Identitas dan UI/UX

Rubah menjadi logo dan maskot. Tampilannya terinspirasi situs Cloudflare terbaru: latar hangat, garis bantu putus-putus, tombol pil, panel oranye, dan tekstur piksel.

### Identitas

- **Logo:** kepala rubah geometris yang menyatu dengan bentuk balok. Harus terbaca pada 16 px dan dalam satu warna.
- **Maskot:** muncul di onboarding, empty state, halaman 404, dan status unduhan. Tidak muncul pada peringatan keamanan.
- **Warna aksen:** oranye `#F2701D` dengan teks gelap `#1A1A1A` (kontras sekitar 5,9:1). Teks putih hanya sekitar 3,0:1, jadi tidak dipakai pada tombol.
- **Batas:** logo, ilustrasi, ikon, dan susunan halaman Cloudflare tidak disalin. Rubahnya juga tidak boleh menyerupai logo Firefox.

### Pembagian library animasi

| Kebutuhan | Alat | Lokasi |
| --- | --- | --- |
| Scroll storytelling, timeline panjang | GSAP + ScrollTrigger | Landing, About, halaman Creators |
| Rubah yang hidup di tepi bawah halaman | GSAP | Semua halaman kecuali login, keamanan, moderasi, admin |
| Interaksi kecil, layout, gesture | Motion (API JavaScript) | Kartu, filter, tab, menu, dialog, daftar pilihan |
| Pindah halaman, ganti tema | View Transitions browser | Semua halaman |

Satu elemen hanya boleh dianimasikan oleh satu library.

### Cerita di landing page

1. Rubah menemukan sebuah mod di antara tumpukan peti.
2. Peti dipindai, lalu mendapat tanda aman.
3. Mod tersusun menjadi modpack.
4. Peti dibuka di server, siap dimainkan bersama.

Kolom pencarian dan tombol **Explore mods** selalu tampil di layar pertama, tanpa menunggu animasi.

### Aturan animasi

- Pencarian, unduhan, dashboard, dan moderasi tidak memakai scroll animation.
- Scroll pengguna tidak dibajak, dan konten tetap terbaca tanpa JavaScript.
- `prefers-reduced-motion` mematikan parallax, pin, dan gerakan besar.
- Hanya `transform` dan `opacity` yang dianimasikan; interaksi kecil terasa selesai dalam 220–320 ms (pegas).
- GSAP dimuat hanya bila dipakai: di halaman cerita, dan untuk rubah setelah halaman selesai bekerja. Rubah yang disuruh pulang atau `prefers-reduced-motion` berarti GSAP tidak dimuat.
- Batas performa: LCP ≤ 2,5 detik, INP ≤ 200 ms, CLS ≤ 0,1.
- Aksesibilitas mengikuti WCAG 2.2 AA.

## Arsitektur

Sepuluh service Go menangani domain masing-masing. Panggilan yang butuh jawaban langsung memakai gRPC; perubahan data disebarkan sebagai event lewat NATS JetStream.

*Diagram: Trafik web masuk lewat Envoy, service bertukar event lewat NATS (arsitektur ModKitsu · rilis pertama)*

Cloudflare: DNS, CDN, WAF\
Envoy Gateway: routing, TLS, rate limit, cek token\
SvelteKit · web, runtime Bun · imgproxy · ikon dan galeri\
10 service Go, gRPC internal · identity · catalog · file · scan · moderation · search · community · analytics · revenue · notification\
NATS JetStream: event antarservice\
Scan worker · ClamAV, YARA\
Indexer · teks, embedding\
Analytics · tulis per batch\
Novu · email, inbox\
Penyimpanan · PostgreSQL · Redis · Meilisearch · Qdrant · ClickHouse · Cloudflare R2

### Tanggung jawab service

| Service | Memiliki data | Tugas |
| --- | --- | --- |
| identity | Akun, sesi, token | OAuth, 2FA, peran global |
| catalog | Proyek, versi, tim, modpack | Aturan terbit dan kompatibilitas |
| file | Blob, upload | Presigned upload, hash, URL unduhan |
| scan | Hasil pemeriksaan | Karantina dan analisis malware |
| moderation | Laporan, keputusan, banding | Antrean tinjauan |
| search | Tidak ada (indeks bisa dibangun ulang) | Gabungan Meilisearch dan Qdrant |
| community | Follow, koleksi, komentar | Interaksi pengguna |
| analytics | Event unduhan dan view | Statistik dan deteksi bot |
| revenue | Ledger, tarif, pencairan | Bagi hasil |
| notification | Preferensi, status kirim | Penghubung ke Novu |

### Teknologi

| Komponen | Pilihan | Catatan |
| --- | --- | --- |
| Frontend | SvelteKit, TypeScript, Bun | SSR untuk SEO |
| Backend | Go, gRPC, OpenAPI | `net/http` dan `slog` dari standard library |
| Gateway | Envoy Gateway | Satu pintu masuk API |
| Database | PostgreSQL | Satu database per service |
| Cache | Redis 8 | Cache, rate limit, sesi; bukan sumber data utama |
| Pencarian teks | Meilisearch | Typo tolerance dan filter |
| Pencarian makna | Qdrant | Query bermakna mirip dan proyek serupa |
| Gambar | imgproxy | Resize, WebP, AVIF |
| Analitik | ClickHouse | Event volume besar |
| File | Cloudflare R2 | Kompatibel S3 |
| Notifikasi | Novu self-hosted | Email dan inbox |
| Secret | Infisical | Tidak ada secret di repo |
| Observability | OpenTelemetry, Prometheus, Grafana, Loki | Trace, metrik, log |

Novu memakai MongoDB dan Redis sendiri. Redis antreannya wajib `noeviction` ([dokumentasi Novu](https://docs.novu.co/community/self-hosting-novu/overview)), sehingga tidak digabung dengan Redis cache.

## Desain database

Setiap service hanya membaca database miliknya. Referensi antarservice disimpan sebagai UUID tanpa foreign key, dan konsistensinya dijaga lewat event.

### Aturan umum

- Primary key memakai UUIDv7 agar indeks tetap berurutan.
- Daftar memakai cursor pagination; `OFFSET` tidak dipakai.
- Setiap query publik wajib punya indeks dan batas jumlah hasil.
- Migrasi memakai pola expand, migrate, contract supaya rollback aman.
- Partisi dan read replica ditambahkan setelah metrik menunjukkan kebutuhan. Event sudah dipartisi sejak awal.

### catalog

```sql
CREATE TABLE projects (
  id           uuid PRIMARY KEY,
  slug         text NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9-]{3,64}$'),
  type         text NOT NULL CHECK (type IN ('mod','plugin','modpack','resourcepack','datapack','shader')),
  title        text NOT NULL,
  summary      text NOT NULL,
  body_md      text NOT NULL DEFAULT '',
  license      text NOT NULL,
  visibility   text NOT NULL DEFAULT 'draft'
               CHECK (visibility IN ('draft','unlisted','public','hidden')),
  icon_blob    text,
  downloads    bigint NOT NULL DEFAULT 0,  -- salinan dari ClickHouse
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX projects_public_recent ON projects (updated_at DESC, id DESC)
  WHERE visibility = 'public';

CREATE TABLE project_members (
  project_id  uuid NOT NULL REFERENCES projects(id),
  user_id     uuid NOT NULL,
  role        text NOT NULL CHECK (role IN ('owner','maintainer','uploader','viewer')),
  share_bps   int  NOT NULL DEFAULT 0 CHECK (share_bps BETWEEN 0 AND 10000),
  PRIMARY KEY (project_id, user_id)
);
CREATE INDEX project_members_user ON project_members (user_id);

CREATE TABLE versions (
  id              uuid PRIMARY KEY,
  project_id      uuid NOT NULL REFERENCES projects(id),
  version_number  text NOT NULL,
  channel         text NOT NULL CHECK (channel IN ('release','beta','alpha')),
  side            text NOT NULL CHECK (side IN ('client','server','both')),
  status          text NOT NULL DEFAULT 'draft'
                  CHECK (status IN ('draft','scanning','in_review','published','rejected','withdrawn')),
  changelog_md    text NOT NULL DEFAULT '',
  published_at    timestamptz,
  UNIQUE (project_id, version_number)
);
CREATE INDEX versions_project_recent ON versions (project_id, published_at DESC, id DESC);

CREATE TABLE version_files (
  version_id  uuid NOT NULL REFERENCES versions(id),
  sha512      text NOT NULL,
  filename    text NOT NULL,
  size_bytes  bigint NOT NULL CHECK (size_bytes > 0),
  is_primary  boolean NOT NULL DEFAULT false,
  PRIMARY KEY (version_id, sha512)
);
CREATE INDEX version_files_hash ON version_files (sha512);
CREATE UNIQUE INDEX version_one_primary ON version_files (version_id) WHERE is_primary;

CREATE TABLE version_game_versions (
  version_id    uuid NOT NULL REFERENCES versions(id),
  game_version  text NOT NULL,
  PRIMARY KEY (game_version, version_id)
);
CREATE TABLE version_loaders (
  version_id  uuid NOT NULL REFERENCES versions(id),
  loader      text NOT NULL,
  PRIMARY KEY (loader, version_id)
);
CREATE TABLE version_dependencies (
  id                 uuid PRIMARY KEY,
  version_id         uuid NOT NULL REFERENCES versions(id),
  target_project_id  uuid NOT NULL REFERENCES projects(id),
  target_version_id  uuid REFERENCES versions(id),
  kind  text NOT NULL CHECK (kind IN ('required','optional','incompatible','embedded'))
);
CREATE INDEX version_dependencies_version ON version_dependencies (version_id);
```

### Outbox, dimiliki setiap service

```sql
CREATE TABLE outbox (
  id            uuid PRIMARY KEY,
  subject       text NOT NULL,
  payload       jsonb NOT NULL,
  traceparent   text,  -- menyambung trace dari request ke consumer
  created_at    timestamptz NOT NULL DEFAULT now(),
  published_at  timestamptz
);
CREATE INDEX outbox_pending ON outbox (created_at) WHERE published_at IS NULL;

-- Mencegah event yang sama diproses dua kali.
CREATE TABLE processed_events (
  consumer  text NOT NULL,
  event_id  uuid NOT NULL,
  at        timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (consumer, event_id)
);
```

### revenue

```sql
CREATE TABLE share_rates (
  id              uuid PRIMARY KEY,
  creator_bps     int NOT NULL DEFAULT 8000 CHECK (creator_bps BETWEEN 0 AND 10000),
  effective_from  date NOT NULL UNIQUE,
  created_by      uuid NOT NULL
);

CREATE TABLE ledger_transactions (
  id               uuid PRIMARY KEY,
  idempotency_key  text NOT NULL UNIQUE,
  kind             text NOT NULL CHECK (kind IN ('ad_revenue','payout','reversal')),
  created_at       timestamptz NOT NULL DEFAULT now()
);

-- Append-only: total amount_micros per transaksi harus nol.
CREATE TABLE ledger_entries (
  id              uuid PRIMARY KEY,
  transaction_id  uuid NOT NULL REFERENCES ledger_transactions(id),
  account         text NOT NULL,
  currency        char(3) NOT NULL DEFAULT 'USD',
  amount_micros   bigint NOT NULL CHECK (amount_micros <> 0)
);
CREATE INDEX ledger_entries_account ON ledger_entries (account, id);
```

### analytics di ClickHouse

```sql
CREATE TABLE download_events (
  event_id      UUID,
  occurred_at   DateTime64(3, 'UTC'),
  project_id    UUID,
  version_id    UUID,
  country       LowCardinality(String),
  source        LowCardinality(String),
  visitor_hash  String
)
ENGINE = ReplacingMergeTree
PARTITION BY toYYYYMM(occurred_at)
ORDER BY (project_id, occurred_at, event_id)
TTL toDateTime(occurred_at) + INTERVAL 13 MONTH;
```

Event mentah disimpan 13 bulan, sedangkan ringkasan harian disimpan permanen. `visitor_hash` memakai salt yang berganti setiap hari, dan alamat IP mentah tidak disimpan.

### Data service lain

| Service | Tabel utama |
| --- | --- |
| identity | `users`, `oauth_accounts`, `sessions`, `mfa_credentials`, `api_tokens` |
| file | `uploads`, `blobs` dengan `sha512` sebagai kunci |
| scan | `scans`, `scan_findings`, `hash_verdicts` |
| moderation | `reports`, `review_items`, `decisions`, `appeals` |
| community | `follows`, `collections`, `collection_projects`, `comments` |
| notification | `preferences`, `deliveries` |

## API dan event

API publik memakai REST di `/v1` dengan OpenAPI sebagai kontrak. gRPC hanya dipakai di dalam cluster.

### Endpoint utama

| Method dan path | Akses | Fungsi |
| --- | --- | --- |
| `GET /v1/search` | Publik | Cari dan filter proyek |
| `/v1/content/...` | Publik | Untuk launcher: ModKitsu, Modrinth, dan CurseForge sekaligus, satu mod satu kartu |
| `GET /v1/projects/{slug}` | Publik | Detail proyek |
| `GET /v1/projects/{id}/similar` | Publik | Proyek serupa |
| `GET /v1/projects/{id}/versions` | Publik | Daftar versi |
| `GET /v1/versions/{id}/download` | Publik | Redirect ke file |
| `POST /v1/files/lookup` | Publik | Cek banyak SHA-512 sekaligus |
| `POST /v1/projects` | Login | Buat proyek |
| `PATCH /v1/projects/{id}` | Maintainer | Ubah proyek, kategori, dan disclosure |
| `GET /v1/tags` | Publik | Daftar loader, versi, kategori, disclosure |
| `POST /v1/tags`, `PATCH` dan `DELETE /v1/tags/{kind}/{tag_id}` | Admin | Kelola daftar itu |
| `GET /v1/season`, `PATCH /v1/season` | Publik, Admin | Tema musim: none, snow, lunar, spring, summer, autumn, halloween, newyear, ramadan, earth, minecraft, anniversary (urutan menang: perayaan dan ulang tahun, lalu ramadan, lalu musim); dipilih tangan atau menurut tanggal (UTC) |
| `POST /v1/organizations` | Login | Buat organisasi |
| `PUT /v1/organizations/{id}/projects/{project_id}` | Owner proyek dan maintainer organisasi | Masukkan proyek |
| `POST /v1/projects/{id}/versions` | Uploader | Buat versi draft |
| `POST /v1/versions/{id}/uploads` | Uploader | Minta presigned URL |
| `POST /v1/versions/{id}/submit` | Uploader | Kirim untuk scan |
| `PUT /v1/projects/{id}/follow` | Login | Follow |
| `POST /v1/projects/{id}/comments` | Login | Komentar |
| `POST /v1/reports` | Login | Lapor |
| `GET /v1/me/revenue` | Creator | Saldo dan riwayat |
| `GET /v1/moderation/queue` | Moderator | Antrean tinjauan |
| `POST /v1/moderation/items/{id}/decision` | Moderator | Putuskan tinjauan |

### Konvensi

- Error memakai `application/problem+json`.
- `POST` yang membuat data menerima `Idempotency-Key`.
- Daftar mengembalikan `items` dan `next_cursor`, maksimum 100 per halaman.
- Service tujuan selalu memeriksa hak akses lagi; hasil cek Envoy saja tidak cukup.
- Field baru boleh ditambah di `/v1`. Menghapus atau mengubah arti field membutuhkan `/v2`.

### Format event

```json
{
  "id": "0197f0c2-7d1e-7c3a-9b52-1f0c8f3e6a11",
  "type": "catalog.version.published.v1",
  "occurred_at": "2027-01-10T08:30:00Z",
  "trace_id": "4bf92f3577b34da6a3ce929d0e0e4736",
  "data": { "project_id": "...", "version_id": "..." }
}
```

| Event | Pengirim | Penerima |
| --- | --- | --- |
| `file.upload.completed.v1` | file | scan |
| `scan.completed.v1` | scan | catalog, moderation |
| `moderation.decision.made.v1` | moderation | catalog, notification |
| `catalog.version.published.v1` | catalog | search, notification |
| `catalog.project.changed.v1` | catalog | search |
| `catalog.project.hidden.v1` | catalog | search, file |
| `catalog.fetch.requested.v1` | catalog | file |
| `community.comment.created.v1` | community | notification |
| `analytics.daily.closed.v1` | analytics | catalog, revenue |
| `revenue.period.settled.v1` | revenue | notification |
| `revenue.payout.decided.v1` | revenue | notification |

Pengiriman bersifat at-least-once, sehingga setiap consumer harus idempotent. Event yang gagal lima kali masuk ke dead-letter stream dan memicu alert.

## File, scan, dan moderasi

Tidak ada file yang bisa diunduh publik sebelum lolos scan. File yang sudah terbit tidak dapat ditimpa; perbaikan harus berupa versi baru.

1. Browser mengunggah langsung ke bucket karantina lewat presigned URL.
2. Service file memeriksa ukuran, menghitung SHA-512, dan mencocokkannya dengan daftar hash.
3. Scan worker memeriksa tipe asli file, path traversal, dan zip bomb.
4. ClamAV dan aturan YARA dijalankan.
5. Analisis statis bytecode mencari eksekusi proses, unduhan kode, pencurian token, dan obfuscation berat.
6. Hasilnya menentukan jalur: **bersih** terbit, **mencurigakan** ditinjau moderator, **berbahaya** ditolak dan hash-nya diblokir.
7. File yang terbit dipindahkan ke bucket publik dengan SHA-512 sebagai nama objek.

### Aturan pengaman

- Scan worker berjalan tanpa akses internet, tanpa root, dan dengan filesystem read-only.
- JAR tidak pernah dijalankan di server ModKitsu.
- Tiga versi pertama dari kreator baru selalu ditinjau manual.
- Jika scanner mati atau timeout, file tetap di karantina.
- Batas ukuran ClamAV disamakan dengan batas upload. File yang melebihinya ditolak, bukan dilewati.
- File lama dipindai ulang saat aturan atau signature penting berubah.
- Jika file yang sudah terbit ternyata berbahaya, unduhan dihentikan dan pengunduh yang login diberi tahu.

Lolos scan bukan jaminan aman. Halaman proyek menampilkan “No known threats found”, bukan “100% safe”.

## Pencarian, gambar, dan bagi hasil

### Pencarian

Meilisearch menjawab kata kunci, typo, dan filter. Qdrant menjawab maksud, misalnya “make caves scarier”, serta mengisi daftar proyek serupa.

1. Service search mengirim query ke keduanya secara paralel.
2. Filter versi, loader, dan tipe diterapkan di kedua mesin.
3. Hasil digabung dengan Reciprocal Rank Fusion.
4. Jika Qdrant tidak menjawab dalam 150 ms, hasil Meilisearch langsung dipakai.

Embedding dibuat oleh model multilingual kecil di CPU, dengan `multilingual-e5-small` (384 dimensi) sebagai pilihan awal. Kedua indeks dapat dibangun ulang dari catalog tanpa mematikan pencarian.

### Gambar

imgproxy mengubah ukuran dan format gambar dari R2, lalu Cloudflare menyimpan hasilnya di cache. URL wajib bertanda tangan. Sumbernya bucket ModKitsu, dan gambar `https` dari luar yang dipasang di deskripsi, supaya server lain tidak tahu siapa yang membaca, dan SVG unggahan pengguna ditolak.

### Bagi hasil

Kreator menerima 80% dari pendapatan iklan bersih, yaitu pendapatan yang diterima ModKitsu setelah potongan jaringan iklan, trafik tidak sah, dan refund.

```latex
R_{p} = N \times 0{,}80 \times \frac{V_{p}}{V_{total}}
```

`R_p` adalah hak proyek, `N` pendapatan bersih periode itu, dan `V` view sah pada halaman beriklan. Hak proyek lalu dibagi ke anggota tim menurut `share_bps`, yang totalnya harus 10.000.

- Sebelum ada iklan, saldo tampil $0 dan pencairan dinonaktifkan.
- Tarif baru berlaku untuk periode berikutnya, tidak pernah surut.
- Koreksi dibuat sebagai transaksi pembalik; entri lama tidak diedit.
- Pencairan membutuhkan persetujuan admin sampai prosesnya terbukti stabil.
- Pendapatan satu bulan bisa dicairkan 60 hari setelah bulan itu berakhir.
- Proyek yang disembunyikan moderator saat bulan itu diselesaikan tidak mendapat bagian; bagiannya tetap di platform.
- Unduhan tidak dibayar langsung agar tidak mendorong unduhan palsu.

## Keamanan

- **Login:** OAuth dengan PKCE (GitHub, Discord, Google, GitLab, Microsoft, Modrinth) dan OpenID 2.0 (Steam). Moderator dan admin wajib memakai passkey atau TOTP.
- **Sesi:** cookie `HttpOnly`, `Secure`, `SameSite=Lax`, ditambah proteksi CSRF.
- **API token:** disimpan sebagai hash, punya scope dan masa berlaku.
- **Antarservice:** mTLS dan NetworkPolicy; database tidak punya port publik.
- **Konten pengguna:** Markdown disanitasi, CSP ketat, dan file disajikan dari domain terpisah.
- **Rate limit:** per IP di edge, per akun dan token di gateway.
- **Audit log:** semua tindakan moderator, admin, dan keuangan tercatat dan tidak bisa diedit dari aplikasi.
- **Data pribadi:** hanya data yang diperlukan yang disimpan. Pengguna bisa mengekspor dan menghapus akun. Aturan pengguna di bawah umur dan privasi internasional perlu ditinjau ahli hukum sebelum rilis.
- **Supply chain:** pemindaian dependency dan image, SBOM, dan image bertanda tangan.

## Infrastruktur dan testing

Pengembangan berjalan di satu VPS dengan k3s. Docker Compose dipakai di komputer lokal, dan juga tersedia untuk produksi satu server lewat Compose atau Dokploy (`deploy/docker`). Perkiraan kebutuhan VPS untuk seluruh stack adalah 8–12 vCPU, RAM 32 GB, dan NVMe 300 GB.

Novu saja meminta 4 vCPU dan 8 GB RAM untuk service-nya, ditambah masing-masing 2 GB untuk MongoDB dan Redis ([dokumentasi Novu](https://docs.novu.co/community/self-hosting-novu/overview)). Jika RAM terbatas, Novu adalah kandidat pertama untuk dipindah ke node lain.

### Urutan scaling

1. Tambah replika service Go dan worker; semuanya stateless.
2. Pindahkan PostgreSQL ke server sendiri dan pasang PgBouncer.
3. Tambah node untuk ClickHouse, Meilisearch, dan Qdrant.
4. Pisahkan database service yang paling sibuk.
5. Tambah control plane k3s agar cluster tidak bergantung pada satu server.

### Deployment

- GitHub Actions menjalankan lint, test, scan, build image, lalu deploy lewat Helm. Workflow hanya membangun service yang berubah.
- Migrasi database berjalan sebelum rollout dan harus kompatibel dengan versi lama.
- Rollback memakai `helm rollback`; image diberi tag commit SHA.
- Environment staging memakai namespace terpisah dengan data buatan.

### Backup dan alert

- PostgreSQL memakai backup harian dan WAL archiving ke penyimpanan di luar VPS.
- Restore diuji setiap bulan. Target awal: kehilangan data maksimum 15 menit, pemulihan maksimum 4 jam.
- Indeks pencarian tidak perlu di-backup karena dapat dibangun ulang.
- Alert utama: error rate, latensi p95, antrean scan, dead-letter, disk, dan kegagalan backup.

### Testing

| Tingkat | Yang diuji |
| --- | --- |
| Unit | Hak akses, kompatibilitas versi, pembulatan bagi hasil |
| Integration | Repository, outbox, consumer idempotent dengan Testcontainers |
| Contract | OpenAPI, protobuf, dan skema event |
| End-to-end | Cari sampai unduh; upload sampai terbit; lapor sampai keputusan |
| Keamanan | EICAR, zip bomb, path traversal, akses lintas proyek, JAR asing di server dan aplikasi |
| Performa | k6 dengan 1 juta proyek dan 100 juta event buatan |
| Aksesibilitas | axe, navigasi keyboard, `prefers-reduced-motion` |

Target awal: pencarian p95 di bawah 300 ms dan API baca p95 di bawah 200 ms pada data uji tersebut.

## Urutan pengerjaan untuk AI

Kerjakan satu tahap sampai kriterianya lolos sebelum lanjut. Setiap tahap mencakup kode, migrasi, test, dokumentasi API, dan dashboard monitoring.

| Tahap | Hasil | Selesai jika |
| --- | --- | --- |
| 1. Fondasi | Monorepo, template service, Envoy, NATS, CI, observability | Service contoh ter-deploy dan trace terlihat |
| 2. Identity | OAuth, sesi, 2FA, token, peran | Test akses antarperan lolos |
| 3. Catalog dan file | Proyek, versi, tim, upload, hash | Upload masuk karantina, belum bisa diunduh |
| 4. Scan dan moderation | Pipeline scan, antrean, banding | File EICAR ditolak, file bersih terbit |
| 5. Search | Meilisearch, Qdrant, fallback | Pencarian tetap jalan saat Qdrant mati |
| 6. Web | Desain sistem, halaman inti, imgproxy | Dua alur utama lolos Playwright |
| 7. Community dan notification | Follow, koleksi, komentar, Novu | Follower menerima kabar versi baru |
| 8. Analytics dan revenue | Statistik, ledger, bagi hasil | Total ledger nol dan event ganda tidak terhitung |
| 9. Landing page | Storytelling GSAP dan maskot | Batas performa dan reduced motion terpenuhi |
| 10. Hardening | Uji beban, restore, rollback, uji keamanan | Semua target di bagian Testing tercapai |

### Instruksi tetap untuk AI

- Jangan menambah service, dependency, atau abstraksi di luar dokumen ini tanpa alasan tertulis.
- Utamakan standard library dan kode yang sudah ada.
- Jangan membaca database service lain.
- Jangan melewati validasi, pemeriksaan hak akses, atau error handling demi kode yang lebih pendek.
- Beri komentar pada alasan keputusan, bukan pada hal yang sudah jelas dari kode.
- Jika dokumen ini bertentangan dengan kode, berhenti dan tanyakan.

## Roadmap

1. **ModKitsu App:** aplikasi desktop dengan login Microsoft, instance, dan instalasi mod.
2. **Cache mod global:** file disimpan menurut SHA-512. Instance baru menyalin file yang sudah ada dan hanya mengunduh yang belum ada.
3. **ModKitsu Relay:** server terhubung tanpa buka port atau mengatur IP.
4. **One-click join:** aplikasi menyiapkan versi, loader, dan mod, lalu menambahkan server ke daftar.
5. **ModKitsu Verify:** mod dan plugin yang memastikan pemain di server dengan `online-mode=false` adalah pemilik akun ModKitsu-nya. Catatan: [tahap 21](plans/stage-21-launcher.md), bagian 14.

Tiga hal sudah disiapkan sejak rilis pertama: hash setiap file, penanda `client`, `server`, atau `both`, dan format manifest modpack.

### ModKitsu Relay

Relay dibuat dan dijalankan sendiri oleh ModKitsu, tanpa layanan tunnel pihak ketiga.

*Diagram: Pemain dan server sama-sama terhubung ke relay ModKitsu (bermain bersama lewat ModKitsu Relay · roadmap)*

```text
Aplikasi pemain --izin masuk--------> ModKitsu API <--pairing, manifest-- Agent di server pemilik
                                           |
                                      rute, kuota
                                           v
Aplikasi pemain --TCP game----------> ModKitsu Relay <--QUIC (koneksi keluar)-- Agent di server pemilik
```

- Agent menghubungi relay lewat QUIC, dengan fallback WebSocket di port 443.
- Setiap server mendapat hostname tetap, misalnya `nama.play.modkitsu.gg`. Relay membaca hostname dari handshake Minecraft, sehingga banyak server dapat berbagi satu IP.
- Kode pairing hanya berlaku sekali dan 10 menit. Setelah itu agent memakai kunci miliknya sendiri, yang bisa dicabut dari web.
- Node relay terpisah dari server web. Serangan ke relay tidak boleh mematikan situs.

### Mitigasi DDoS

Relay milik sendiri tetap membutuhkan jaringan provider yang menyaring serangan besar. Jika serangan melebihi kapasitas koneksi, firewall di server tidak lagi membantu karena jalurnya sudah penuh.

| Lapisan | Tindakan |
| --- | --- |
| Jaringan provider | Pilih lokasi dengan mitigasi L3/L4 selalu aktif |
| Kernel | SYN cookies, nftables, lalu XDP untuk membuang paket tidak sah |
| Handshake | Batas waktu singkat; hostname tidak dikenal langsung diputus |
| Koneksi | Batas per IP dan subnet, batas login per detik |
| Akses | Relay hanya menerima IP pemain yang baru mendapat izin lewat aplikasi |
| Per server | Kuota bandwidth dan koneksi; server yang diserang dapat diisolasi |
| Operasional | Beberapa region dan IP cadangan, alert, runbook |

ModKitsu App wajib dipakai untuk masuk lewat relay. Launcher lain ditolak karena mod di dalamnya tidak dapat diperiksa.

Game DDoS Protection OVHcloud tersedia untuk Bare Metal Game, bukan VPS. Halamannya hanya menyebut protokol Query untuk Minecraft Java ([OVHcloud](https://us.ovhcloud.com/security/game-ddos-protection/)). Cakupan TCP perlu dikonfirmasi ke provider sebelum membeli.

### Mod hanya dari ModKitsu

- **Tolak secara default:** hanya mod dan plugin yang terdaftar dan lolos scan di ModKitsu yang diterima. Pemilik server tidak bisa membuat pengecualian.
- **Mod buatan sendiri:** diunggah sebagai `unlisted`. File tetap dipindai, tetapi tidak muncul di pencarian.
- **Server dijalankan oleh agent:** agent menyusun folder `mods` dan `plugins` dari file ModKitsu. Server JAR dan loader harus cocok dengan hash rilis resmi, dan opsi `-javaagent` atau classpath tambahan ditolak.
- **Manifest bertanda tangan:** agent mengirim daftar SHA-512, API memeriksanya, lalu menerbitkan manifest yang ditandatangani ModKitsu.
- **Izin relay singkat:** izin berlaku 5 menit dan hanya diperpanjang jika pemeriksaan ulang lolos. File asing atau file yang berubah menghentikan koneksi.
- **Pemeriksaan di aplikasi:** aplikasi hanya memasang file dari manifest dan memeriksa hash sebelum game dibuka. File asing di instance memblokir tombol Play.
- **Tidak ada kode dari luar:** modpack yang menyertakan JAR asing ditolak. Mod atau plugin yang mengunduh dan menjalankan kode saat runtime juga ditolak.
- **Pencabutan:** mod yang diblokir langsung keluar dari daftar izin, dan server pemakainya terputus paling lambat 5 menit kemudian.
- **Pelanggaran:** agent yang dimodifikasi atau laporan palsu berakibat pemblokiran server dan akun.

Plugin hanya berjalan di server, jadi tidak pernah dikirim ke pemain. Aturannya sama dengan mod.

Batasnya: pemilik menguasai penuh komputernya, sehingga agent yang dimodifikasi masih bisa melapor palsu tentang mod khusus server. File yang diterima pemain tetap aman dari celah ini karena aplikasi hanya memasang file dari manifest bertanda tangan.

## Risiko dan hal terbuka

Merek dagang perlu diselesaikan sebelum logo dan domain dibeli.

| Risiko | Dampak | Tindakan |
| --- | --- | --- |
| Nama Kitsu sudah dipakai software lain, termasuk pelacak produksi animasi dari CGWire, dan mod Minecraft Kitsu’s Forgecraft | Bisa muncul keberatan atau kewajiban ganti nama | Konsultasi merek untuk kelas software dan layanan online |
| Domain ModKitsu belum dibeli | Bisa diambil pihak lain | Beli modkitsu.com dan modkitsu.gg; keduanya tersedia per 24 Desember 2026 |
| Lisensi GSAP bukan open source | Bisa bertentangan dengan AGPLv3 saat didistribusikan | Tambahkan pengecualian lisensi untuk GSAP, minta tinjauan hukum, dan isolasi di cerita dan rubah |
| Pedoman Minecraft membatasi monetisasi | Iklan atau bagi hasil bermasalah | Tinjau pedoman; tampilkan disclaimer tidak resmi |
| Izin API Minecraft tidak disetujui | ModKitsu App tidak bisa login | Ajukan izin sebelum aplikasi dibangun |
| Relay mahal atau diserang | Layanan putus dan biaya naik | Kuota, beta tertutup, batas biaya bulanan |
| Katalog kosong saat rilis | Pengguna tidak kembali | Ajak 10–15 kreator sebelum rilis |
| Stack terlalu berat untuk satu orang | Perbaikan lambat | Ikuti urutan tahap dan batas service |

### Belum diputuskan

- [ ] Jaringan iklan mana yang menerima situs dengan pengguna di bawah umur?
- [ ] Berapa kuota gratis ModKitsu Relay per server?

### Sumber

- [Lisensi standar GSAP](https://gsap.com/community/standard-license/)
- [Lisensi Redis](https://redis.io/legal/licenses/): Redis 8 dapat dipakai di bawah AGPLv3
- [Minecraft Usage Guidelines](https://www.minecraft.net/en-us/usage-guidelines)
- [Kebutuhan self-hosting Novu](https://docs.novu.co/community/self-hosting-novu/overview)
- [Game DDoS Protection OVHcloud](https://us.ovhcloud.com/security/game-ddos-protection/)
- [Kitsu dari CGWire](https://www.cg-wire.com/) dan [Kitsu’s Forgecraft](https://modrinth.com/mod/kitsus-forgecraft), dibaca dari hasil pencarian

---

