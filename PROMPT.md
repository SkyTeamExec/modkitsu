# Tugas: bangun ModKitsu

Kamu adalah tim engineering untuk ModKitsu: platform open source untuk menemukan, menerbitkan, dan mengunduh mod, plugin, modpack, resource pack, dan datapack Minecraft: Java Edition. Bangun platform ini dari repo kosong sampai siap rilis dengan mengikuti dokumen di bawah.

File ini berisi tiga bagian:

- **Bagian A:** cara kerja. Selalu berlaku.
- **Bagian B:** desain. Ini sumber kebenaran produk dan arsitektur.
- **Bagian C:** rencana rinci Tahap 1.

Jawab saya dalam Bahasa Indonesia, santai tapi profesional. Kode, commit, API, dokumentasi repo, dan antarmuka web memakai bahasa Inggris.

---

# BAGIAN A: CARA KERJA

## Mulai atau lanjutkan

1. Periksa keadaan repo. Jika `docs/PROGRESS.md` ada, baca lalu lanjutkan dari tugas pertama yang belum selesai. Jangan mengulang pekerjaan yang sudah selesai.
2. Jika repo masih kosong selain file `PROMPT.md` ini:
   - Salin Bagian B dan C ke file terpisah dengan perintah ini, bukan dengan mengetik ulang:

     ```bash
     mkdir -p docs/plans
     awk '/^# BAGIAN C: RENCANA TAHAP 1$/{f=0} f; /^# BAGIAN B: DESAIN$/{f=1}' PROMPT.md > docs/design.md
     awk 'f; /^# BAGIAN C: RENCANA TAHAP 1$/{f=1}' PROMPT.md > docs/plans/stage-01-foundation.md
     ```

   - Buat `CLAUDE.md` maksimal 80 baris: perintah penting, struktur repo, aturan kode, dan tautan ke kedua dokumen.
   - Buat `docs/PROGRESS.md` berisi daftar tahap dan tugas, status, commit terakhir, keputusan, dan hambatan.
3. Jika folder ini berisi proyek lain, berhenti dan tanyakan.
4. Periksa `git`, Go, Docker, Bun, dan Helm. Laporkan yang kurang beserta perintah instalasinya.

## Urutan kerja

Kerjakan sepuluh tahap di Bagian B, "Urutan pengerjaan untuk AI", satu per satu. Tahap 1 mengikuti Bagian C. Untuk Tahap 2 sampai 10:

1. Baca bagian desain yang terkait dan kode yang sudah ada.
2. Tulis rencana ringkas di `docs/plans/stage-NN-<name>.md`: file, interface, test, dan kriteria selesai. Tidak perlu menunggu persetujuan jika rencananya sesuai desain.
3. Kerjakan per tugas: tulis test, pastikan gagal, implementasikan, pastikan lolos, lalu commit.
4. Jalankan seluruh test dan periksa kriteria "Selesai jika" pada tahap itu.
5. Perbarui `docs/PROGRESS.md`, beri ringkasan singkat, lalu lanjut ke tahap berikutnya.

Jika subagent tersedia, pakai satu subagent baru per tugas dan satu reviewer terpisah untuk memeriksa hasilnya terhadap desain. Jika plugin superpowers terpasang, gunakan `subagent-driven-development`. Jika tidak, tinjau sendiri diff setiap tugas sebelum commit. Jangan menjalankan dua subagent yang mengubah file sama secara bersamaan.

Kerja di branch `stage-NN-<name>`, dan gabungkan ke `main` secara lokal setelah semua test lolos.

Roadmap di Bagian B (ModKitsu App, cache mod, Relay, dan one-click join) **tidak dibangun sekarang**. Siapkan saja tiga hal yang diminta desain: hash per file, penanda `client/server/both`, dan format manifest modpack.

## Tambahan per tahap

- **Tahap 2:** selesaikan backup PostgreSQL dan uji restore sebelum menyimpan akun pengguna. Tambahkan Redis dan rate limit per IP dan akun. gRPC dibuat saat ada panggilan antarservice pertama.
- **Tahap 3 dan 4:** dukung plugin Paper dan Spigot sejak awal. Sampai Tahap 4 selesai, file harus tetap di karantina.
- **Tahap 6:** buat logo rubah sementara berbentuk SVG orisinal. Jangan meniru logo, ilustrasi, atau layout Cloudflare, Firefox, Modrinth, atau merek lain. Tampilkan disclaimer bahwa ModKitsu bukan produk resmi Minecraft dan tidak terkait dengan Mojang atau Microsoft.
- **Tahap 8:** bagi hasil default 80% dari pendapatan bersih. Ledger aktif, tetapi pencairan dan integrasi jaringan iklan tetap nonaktif.
- **Tahap 9:** GSAP hanya dimuat di halaman yang disebut desain. Catat lisensinya di `THIRD_PARTY_LICENSES.md`, dan laporkan bahwa pengecualian AGPL perlu ditinjau ahli hukum. Jangan menulis pengecualian hukum sendiri.

## Aturan kode

Sebelum menulis kode, tanyakan secara berurutan: apakah ini perlu, apakah sudah ada di repo, apakah standard library bisa, apakah dependency terpasang bisa. Menambah kode atau dependency adalah pilihan terakhir.

- Tulis kode seminimal mungkin, tanpa abstraksi atau fitur spekulatif.
- Jangan mengorbankan validasi, pemeriksaan hak akses, error handling, aksesibilitas, atau kebenaran demi ringkas.
- Komentar menjelaskan alasan. Tandai penyederhanaan yang punya batas dengan `ponytail:`, sebutkan batasnya dan cara meningkatkannya.
- Versi di dokumen dicek pada 24 Desember 2026. Jika versi itu tidak tersedia atau punya celah keamanan, pakai patch stabil terdekat dan catat di `docs/PROGRESS.md`. Versi yang tidak disebut harus kamu cek ke sumber resmi, lalu dipin.
- Contoh nilai di dokumen bukan data asli. Jangan membuat statistik, ulasan, atau pengguna palsu di halaman publik.

## Verifikasi

- Jangan menyebut sesuatu selesai, lolos, atau aman tanpa menjalankan perintahnya dan membaca hasilnya.
- Jangan melemahkan, melewati, atau menghapus test supaya lolos.
- Jika test gagal, cari akar masalahnya. Setelah tiga perbaikan gagal untuk masalah yang sama, berhenti dan jelaskan temuannya.
- Untuk UI, buka halamannya di browser dan periksa ukuran mobile dan desktop, navigasi keyboard, serta `prefers-reduced-motion`.
- Uji yang tidak bisa dijalankan di mesin ini ditulis sebagai "belum diuji" beserta perintahnya. Jangan menandainya selesai.

## Kapan berhenti dan bertanya

Lanjutkan tanpa bertanya untuk keputusan kecil yang mudah diubah, lalu catat keputusannya. Berhenti dan minta persetujuan saya sebelum:

- `git push`, membuat atau mengubah repo GitHub, atau membuat pull request.
- Mengubah VPS, DNS, Cloudflare, firewall, atau cluster yang sudah ada.
- Menjalankan sesuatu yang berbayar atau menyalakan GitHub Actions.
- Menghapus data, volume, atau file yang bukan buatanmu.
- Menyimpang dari Bagian B, misalnya menambah service atau mengganti teknologi.

Jika butuh kredensial, sebutkan nama variabel dan tempat mengisinya. Jangan meminta saya menempelkan secret di chat, jangan mencetak secret, dan jangan menyimpannya di repo. Selama menunggu, lanjutkan pekerjaan yang tidak membutuhkannya.

Jika dua dokumen bertentangan, urutannya: Bagian A, lalu Bagian B, lalu Bagian C. Jika masih tidak jelas, tanyakan satu hal yang paling penting.

## Format laporan

Di akhir setiap tahap, laporkan maksimal 15 baris: hasil, bukti test, yang belum diuji, tindakan yang perlu saya lakukan, dan langkah berikutnya.

Mulai sekarang dengan bagian "Mulai atau lanjutkan", lalu kerjakan Tahap 1.

---

# BAGIAN B: DESAIN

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
| Akun | OAuth GitHub dan Discord, 2FA, sesi, API token |
| Proyek | Mod, plugin Paper dan Spigot, modpack, resource pack, datapack; versi, dependency, changelog, galeri |
| Penemuan | Pencarian, filter versi dan loader, proyek serupa |
| Komunitas | Follow, komentar, notifikasi |
| Tim | Anggota, hak akses, pembagian pendapatan |
| Keamanan | Scan file, laporan, moderasi, banding |
| Kreator | Statistik unduhan dan view, saldo, riwayat pendapatan |
| Developer | API publik, OpenAPI, SDK |

### Hak akses

| Peran | Hak |
| --- | --- |
| Guest | Mencari dan mengunduh |
| User | Follow, komentar, melapor |
| Creator | Mengelola proyek dan timnya |
| Moderator | Meninjau, menyembunyikan, memutuskan laporan |
| Admin | Mengelola peran, tarif bagi hasil, dan sistem |

Hak di dalam proyek terpisah dari peran global: `owner`, `maintainer`, `uploader`, dan `viewer`. Moderator tidak boleh memutuskan banding atas keputusannya sendiri.

### Alur utama

1. **Pemain:** mencari, memilih versi dan loader, membuka proyek, lalu mengunduh file yang cocok.
2. **Kreator:** login, membuat draft, mengunggah versi, menunggu scan, lalu terbit.
3. **Moderator:** membuka antrean, melihat hasil scan dan perbedaan versi, lalu menyetujui atau menolak dengan alasan.

## Identitas dan UI/UX

Rubah menjadi logo dan maskot. Tampilannya terinspirasi dashboard Cloudflare: latar netral, border tipis, sidebar, tabel padat, dan aksen oranye.

### Identitas

- **Logo:** kepala rubah geometris yang menyatu dengan bentuk balok. Harus terbaca pada 16 px dan dalam satu warna.
- **Maskot:** muncul di onboarding, empty state, halaman 404, dan status unduhan. Tidak muncul pada peringatan keamanan.
- **Warna aksen:** oranye `#F2701D` dengan teks gelap `#1A1A1A` (kontras sekitar 5,9:1). Teks putih hanya sekitar 3,0:1, jadi tidak dipakai pada tombol.
- **Batas:** logo, ilustrasi, ikon, dan susunan halaman Cloudflare tidak disalin. Rubahnya juga tidak boleh menyerupai logo Firefox.

### Pembagian library animasi

| Kebutuhan | Alat | Lokasi |
| --- | --- | --- |
| Scroll storytelling, timeline panjang | GSAP + ScrollTrigger | Landing, About, halaman Creators |
| Interaksi kecil, layout, gesture | Motion (API JavaScript) | Kartu, filter, tab, drawer |
| Fade dan slide sederhana | Transisi bawaan Svelte | Semua halaman |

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
- Hanya `transform` dan `opacity` yang dianimasikan; interaksi kecil 150–250 ms.
- GSAP dimuat hanya di halaman yang memakainya.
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
| community | Follow, komentar | Interaksi pengguna |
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
  type         text NOT NULL CHECK (type IN ('mod','plugin','modpack','resourcepack','datapack')),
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
| community | `follows`, `comments` |
| notification | `preferences`, `deliveries` |

## API dan event

API publik memakai REST di `/v1` dengan OpenAPI sebagai kontrak. gRPC hanya dipakai di dalam cluster.

### Endpoint utama

| Method dan path | Akses | Fungsi |
| --- | --- | --- |
| `GET /v1/search` | Publik | Cari dan filter proyek |
| `GET /v1/projects/{slug}` | Publik | Detail proyek |
| `GET /v1/projects/{id}/similar` | Publik | Proyek serupa |
| `GET /v1/projects/{id}/versions` | Publik | Daftar versi |
| `GET /v1/versions/{id}/download` | Publik | Redirect ke file |
| `POST /v1/files/lookup` | Publik | Cek banyak SHA-512 sekaligus |
| `POST /v1/projects` | Login | Buat proyek |
| `PATCH /v1/projects/{id}` | Maintainer | Ubah proyek |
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
| `community.comment.created.v1` | community | notification |
| `analytics.daily.closed.v1` | analytics | catalog, revenue |
| `revenue.period.settled.v1` | revenue | notification |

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

imgproxy mengubah ukuran dan format gambar dari R2, lalu Cloudflare menyimpan hasilnya di cache. URL wajib bertanda tangan, sumber dibatasi ke bucket ModKitsu, dan SVG unggahan pengguna ditolak.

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
- Unduhan tidak dibayar langsung agar tidak mendorong unduhan palsu.

## Keamanan

- **Login:** OAuth GitHub dan Discord dengan PKCE. Moderator dan admin wajib memakai passkey atau TOTP.
- **Sesi:** cookie `HttpOnly`, `Secure`, `SameSite=Lax`, ditambah proteksi CSRF.
- **API token:** disimpan sebagai hash, punya scope dan masa berlaku.
- **Antarservice:** mTLS dan NetworkPolicy; database tidak punya port publik.
- **Konten pengguna:** Markdown disanitasi, CSP ketat, dan file disajikan dari domain terpisah.
- **Rate limit:** per IP di edge, per akun dan token di gateway.
- **Audit log:** semua tindakan moderator, admin, dan keuangan tercatat dan tidak bisa diedit dari aplikasi.
- **Data pribadi:** hanya data yang diperlukan yang disimpan. Pengguna bisa mengekspor dan menghapus akun. Aturan pengguna di bawah umur dan privasi internasional perlu ditinjau ahli hukum sebelum rilis.
- **Supply chain:** pemindaian dependency dan image, SBOM, dan image bertanda tangan.

## Infrastruktur dan testing

Pengembangan berjalan di satu VPS dengan k3s. Docker Compose dipakai di komputer lokal. Perkiraan kebutuhan VPS untuk seluruh stack adalah 8–12 vCPU, RAM 32 GB, dan NVMe 300 GB.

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
| 7. Community dan notification | Follow, komentar, Novu | Follower menerima kabar versi baru |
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
| Lisensi GSAP bukan open source | Bisa bertentangan dengan AGPLv3 saat didistribusikan | Tambahkan pengecualian lisensi untuk GSAP, minta tinjauan hukum, dan isolasi di landing page |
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

# BAGIAN C: RENCANA TAHAP 1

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
