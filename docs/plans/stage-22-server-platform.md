# Tahap 22: platform server (control plane + agent)

Status: **sedang dikerjakan**. Ditulis dan direvisi 2026-12-30.

Istilah: *control plane* = backend dan dashboard ModKitsu. *Node* = VPS Linux milik user yang terpasang agent.
*Server* = satu instance Minecraft di node. *Listing* = profil publik server.

Prinsip: data dan resource user tetap di infrastruktur user. ModKitsu menyimpan metadata, konfigurasi, audit log,
dan metrik. File, log console, backup, dan database tidak disimpan di ModKitsu.

## Status pengerjaan (2026-12-30)

Fase 1 sudah dirilis (v0.11.0): layanan `fleet`, daftar server, pendaftaran node dengan 2FA, paket, pembayaran
yang dicatat admin, buat/start/stop/restart/ganti versi/hapus server (vanilla, Paper, Fabric), console live, file
manager, pasang/perbarui/matikan/hapus plugin dan mod, grafik satu jam terakhir, anggota dan role, penjelasan dan
notifikasi crash, relay, pembaruan agent bertanda tangan dengan rollback, halaman web (`/servers`, `/nodes`,
`/server-list`, `/admin/fleet`), dan halaman yang sama di launcher dengan tombol Join.

Dari Fase 2 sudah ada: langganan yang dibayar sendiri lewat PayPal (`/settings/plan`), snapshot server yang tetap di
node pemiliknya (sekarang, terjadwal, unduh, kembalikan), loader Purpur, Folia, Leaves, NeoForge, Forge dan Quilt,
grafik penyimpanan, disk dan jaringan, serta file manager dengan editor, klik kanan, salin, pindah dan pintasan.
Memasang plugin dan mod juga ada, tanpa pratinjau dependensi dan tanpa rollback.

Belum dikerjakan: icon sendiri per server, uji keterjangkauan port, kuota disk per server, notifikasi bila snapshot
otomatis gagal (hanya tampil di halamannya), sisa Fase 2 (loader lain, pemain dan world, backup ke S3, jadwal
umum, monitoring 30 hari) dan Fase 3.

Belum diuji: webhook bertanda tangan asli dari PayPal dan akun live (di sandbox PayPal pembayaran sudah disetujui, ditangkap sekali, dan di-refund), game Minecraft sungguhan lewat relay, node arm64, node di balik CGNAT sungguhan, launcher di macOS.
Pembaruan agent mati sampai pemilik membuat kuncinya ([panduan](../runbooks/agent-release.md)).

Berbeda dari rencana di bawah:

1. Protokol agent memakai JSON lewat WebSocket (`platform/nodeproto`), bukan Protobuf.
2. Podman dijalankan sebagai root dengan `--user` tanpa hak istimewa, `--cap-drop=ALL` dan `no-new-privileges`,
   bukan rootless/Quadlet.
3. Berkas kebijakan node adalah `/etc/modkitsu/policy.json`, bukan `policy.toml`.
4. Operasi file di node berjalan sebagai root yang dikurung `os.Root` lalu `chown` ke user server, bukan sebagai
   user server itu.
5. Undangan server ada di `/v1/me/server-invitations`, karena `/v1/me/invitations` sudah dipakai organisasi.
6. Relay: tidak ada jalur WebSocket untuk node yang UDP-nya ditutup, tidak ada PROXY protocol (server tidak melihat
   IP pemain), dan tidak ada batas bandwidth. Hanya ada satu batas bersama (512) untuk koneksi yang belum
   menunjukkan tiket. Relay saling terhubung: pemain masuk lewat relay tercepat, bisa diteruskan lewat relay kedua di
   dekat node, dan pindah ke relay lain tanpa keluar dari game saat satu relay mati (dirilis di v0.12.0). Selama game berjalan, program lain di komputer pemain bisa memakai pintu lokal launcher.
7. Unggahan file lewat launcher ditampung di memori.
8. Plan hanya membatasi node, server dan pemain relay (keputusan pemilik): RAM, disk dan snapshot adalah milik mesin user.
9. Langganan tidak punya tabel sendiri: `user_plans` ditambah `renews`, dan `invoices` menyimpan order PayPal. Kejadian
   ganda dikenali dari `capture_id` yang unik, bukan dari tabel `payment_events`.
10. Refund penuh dari PayPal mencabut masa plan yang dibayar; refund sebagian diurus admin dengan tangan.

## 0. Keputusan pemilik (2026-12-30)

1. `design.md` diperbarui: platform server masuk cakupan (mesin tetap milik user, jadi bukan hosting).
2. Semua server, dengan atau tanpa relay, boleh memakai mod dan plugin dari Modrinth, CurseForge, dan katalog ModKitsu.
3. Cape custom dibuka lagi, dengan antrean moderasi (sekarang ditutup oleh `ourCape` di `services/identity/skins.go`).
4. Tab autocomplete **disingkirkan dulu**.
5. Runtime ditambah **Docker**.
6. Fase 1 dirilis **sekaligus**.
7. 2FA **wajib** untuk mendaftarkan node dan aksi berbahaya, dengan penjelasan bahwa itu demi keamanan server user.
8. Daftar mod **tidak di-cache**; kecepatan dicapai dengan cara lain (bagian 6).
9. Akun gratis dibatasi **1 server**; lebih dari itu lewat *plan*. Semua angka diatur admin, tidak ditanam di kode.
10. **Relay** dipakai untuk server tanpa IP publik (bagian 6a); opsional, bisa dimatikan. Tidak memakai WireGuard.
    Gratis 10 pemain lewat relay; relay bisa lebih dari satu dan berada di luar server utama.
12. Join lewat relay **wajib memakai launcher ModKitsu**.
13. Langganan berbayar masuk cakupan; pembayaran pertama **PayPal** saja (bagian 3b).
11. Control plane **juga bisa dipakai dari launcher**, bukan hanya dari web.
14. Langganan ditagih **manual dengan jatuh tempo**, tanpa debit otomatis. Relay masuk **Fase 1**. Cape gratis.
    Node hanya Linux. Menurut pemilik, pencatatan mod terpasang tidak melanggar syarat CurseForge.

## 1. Analisis codebase

### Yang sudah ada dan dipakai ulang

| Kebutuhan | Yang dipakai | Lokasi |
| --- | --- | --- |
| Login, sesi, CSRF, rate limit, 2FA, role global | `auth.Middleware`, `Introspect` lewat gRPC mTLS. API token ditolak bila `Rule.Scope` kosong | `platform/auth`, `services/identity` |
| Kerangka service, migrasi, outbox, event | `service.Main`, `platform/event` | `platform/`, contoh `services/ping` |
| Audit log yang tidak bisa diubah | pola trigger `audit_log_is_append_only` | `services/identity/migrations/00001_init.sql` |
| Notifikasi inbox, email, pembaruan live | event NATS → `notification`; `announce` lewat `pg_notify` | `services/notification` |
| Pencarian dan versi Modrinth, CurseForge, katalog | proxy tanpa cache | `services/search` |
| Install loader, Java, rencana dependensi | logika Rust di launcher, jadi acuan (agent ditulis Go) | `launcher/core/src/{loader,java,content}.rs` |
| Format daftar mod untuk launcher | format modpack | `docs/modpack-format.md` |
| Tanda tangan rilis | pola rilis launcher | `launcher/release.ts` |
| Laporan dan moderasi | antrean yang ada | `services/moderation` |

### Yang terdampak

| Bagian | Perubahan |
| --- | --- |
| **Service baru `fleet`** | node, server, listing, anggota, perintah, audit, koneksi agent |
| **Binary baru `agent/`** | agent + helper untuk node |
| `deploy/` | database `fleet`, route Envoy (dev dan `app.yaml`) dengan WebSocket tanpa timeout, chart, `up.sh`, smoke test |
| `services/search` | RPC gRPC baru: cari rilis yang cocok dan dependensinya |
| `services/notification` | jenis notifikasi baru, lewat event `fleet.*` |
| `services/identity` | cape per server, penghapusan akun (event erase yang sudah ada) |
| `services/moderation` | target laporan baru: listing, cape |
| `web/` | route `/servers`, `/nodes`, `/server-list`, `/admin/fleet`; menu di `SideNav`; kebijakan privasi (IP di audit) |
| `launcher/` | sinkronisasi mod client, Rich Presence, cape (Fase 3) |
| `api/openapi.yaml` | endpoint baru di `/v1`; hanya menambah, **tidak ada breaking change** |

## 2. Arsitektur

### Pendekatan

| Pendekatan | Untung | Rugi |
| --- | --- | --- |
| **A. Satu service `fleet` (dipilih)** | satu database, satu pemeriksaan izin, paling sedikit RAM | koneksi agent dan API ada di satu proses |
| B. `fleet` + `agent-gateway` + `listing` | skala terpisah | tiga deploy, RAM server produksi sudah mepet |
| C. Fitur ditempel ke `catalog` | tanpa service baru | mencampur dua domain, melanggar batas service |

B bisa ditempuh nanti: gateway dipisah bila jumlah koneksi agent membebani API.

```text
Browser ──HTTPS / WebSocket──> Envoy ──> fleet ──> PostgreSQL (fleet)
                                           │  └──> ClickHouse (metrik, TTL 30 hari)
                                           │  └──> NATS ──> notification
                                           ▲
                          WSS keluar (443) │
                              modkitsu-agent (tanpa root)
                                    │ unix socket, perintah bertipe
                              modkitsu-helper (root, sempit)
                                    │
                     systemd unit per server: native | Podman rootless | Docker
                                    │
                     Minecraft + plugin/mod pendamping untuk metrik (Fase 2)
```

### Node dan agent

- **Sistem yang didukung:** Ubuntu 22.04/24.04, Debian 12/13; amd64 dan arm64; systemd dengan cgroup v2. Mode
  Podman butuh Podman ≥ 4.4 (Quadlet), jadi Ubuntu 22.04 memakai native atau Docker. Versi tiap distro dipastikan di spike.
- **Windows** dipakai lewat WSL2 dengan systemd aktif (belum diuji; WSL bisa berhenti saat PC tidur). **macOS belum
  didukung**: tidak punya systemd maupun cgroup, dan Docker/Podman di sana berjalan dalam VM. Linux didahulukan.
- **Instalasi:** `curl -fsSL https://modkitsu.com/agent.sh | sudo sh -s -- --token <token>`. Token sekali pakai,
  berlaku 10 menit, disimpan sebagai hash. Skrip memverifikasi tanda tangan binary sebelum memasang.
  Alternatif tanpa token: `modkitsu-agent link` menampilkan kode yang dimasukkan di web.
- **Identitas:** agent membuat dua pasang kunci di node: Ed25519 (identitas) dan X25519 (menerima rahasia). Hanya kunci
  publik yang dikirim. Cabut dari web = koneksi diputus saat itu juga.
- **Dua proses:** `agent` memegang jaringan dan parsing, tanpa root. `helper` berjalan sebagai root dan hanya menerima
  daftar operasi tetap (buat user server, tulis unit, start/stop, pasang file di direktori server).
- **Kebijakan lokal** (`/etc/modkitsu/policy.toml`, hanya bisa diubah pemilik node di VPS): izinkan custom startup
  (default **tidak**), izinkan image container apa saja (default **tidak**), rentang port, batas resource total.
  Control plane tidak bisa melonggarkannya.
- **Update:** binary ditandatangani kunci rilis yang disimpan **offline**, bukan di control plane. Agent menyimpan versi
  lama; bila versi baru tidak tersambung dalam 2 menit, otomatis rollback. Server Minecraft tidak ikut berhenti karena
  proses mereka dimiliki systemd, bukan agent.

### Runtime

Satu antarmuka `Runtime`: `install, start, stop, kill, send, logs, stats, remove`. Ketiganya dibungkus satu unit
systemd per server, jadi console (stdin lewat socket, output ke journald), auto restart, dan jadwal sama persis.

| | Native | Podman | Docker |
| --- | --- | --- | --- |
| Proses | Java langsung | container rootless lewat Quadlet | `docker run -i` di dalam unit |
| Berjalan sebagai | satu user Linux per server | satu user Linux per server | user non-root di dalam container |
| Daemon root | tidak | tidak | **ya** (Docker Engine) |
| Isolasi | `NoNewPrivileges`, `ProtectSystem=strict`, hanya direktori server yang bisa ditulis, `PrivateTmp`, `ProtectProc=invisible` | namespace user, root filesystem read-only, capability dibuang | `--user`, `--cap-drop ALL`, `no-new-privileges`, `--read-only`, tanpa `--privileged` |
| Batas | `MemoryMax`, `CPUQuota`, `TasksMax` | sama | `--memory`, `--cpus`, `--pids-limit` |

- **Akses socket Docker setara root.** Hanya `helper` yang memanggil Docker, dengan argumen tetap; `agent` dan web tidak
  pernah menyentuh socket, dan user tidak bisa menambah mount atau flag.
- Docker membuka port **melewati aturan `ufw`**. Installer dan halaman jaringan mengatakannya.
- Menghentikan klien `docker run` tidak selalu menghentikan container, jadi unit memakai `ExecStop=docker stop`.
- Installer memakai Docker atau Podman yang sudah ada; ia tidak memasang keduanya tanpa diminta.
- Disk hanya diukur berkala; quota keras butuh filesystem dengan project quota.

**RCON tidak dinyalakan.** Command dikirim lewat stdin, jadi tidak ada port yang bisa terekspos.

### Protokol agent

WebSocket di atas TLS 1.3 ke `agent.modkitsu.com`, pesan Protobuf (sudah dipakai di repo). Autentikasi di tingkat
aplikasi: server mengirim nonce, agent menandatanganinya dengan Ed25519. Ini tetap jalan di balik proxy, tidak seperti
client certificate. 

| Arah | Pesan |
| --- | --- |
| agent → fleet | `Hello` (versi, kemampuan, kebijakan), `Heartbeat`, `State` (status tiap server), `Ack`, `Progress`, `Result`, `Event` (crash, OOM, disk), `Metrics`, `StreamData` |
| fleet → agent | `Command {id, kind, generation, deadline, actor}`, `Cancel`, `OpenStream` (console, file), `Revoke` |

- **Hanya perintah bertipe.** Tidak ada pesan "jalankan shell".
- **Idempotent:** agent mencatat `id` yang sudah dikerjakan; kiriman ulang mengembalikan hasil lama.
- **Status perintah:** `queued → sent → running → succeeded | failed | expired | cancelled`.
- **Putus koneksi:** perintah daya kedaluwarsa dalam 60 detik agar server tidak tiba-tiba mati berjam-jam kemudian.
  Konfigurasi dikirim sebagai *desired state* bernomor `generation`; yang terbaru menang.
- **Control plane mati:** server tetap berjalan, jadwal dan auto restart tetap dijalankan agent. Event dan metrik
  disimpan agent (dibatasi 24 jam) lalu dikirim saat tersambung.
- **File** dialirkan melalui `fleet` tanpa disimpan, dipotong per 8 MiB (proxy Cloudflare membatasi body 100 MB).
  Unduhan besar memakai hostname "DNS only".

### Rahasia milik user

Kredensial S3 dan admin database langsung disegel dengan kunci X25519 node; `fleet` hanya menyimpan ciphertext dan
tidak pernah menampilkannya lagi. Akibatnya, memindahkan server ke node lain meminta kredensial diisi ulang.
Backup terenkripsi memakai format `age`: node hanya menyimpan kunci publik, kunci privat dipegang user.

## 3. Model data dan API

### Database `fleet`

| Tabel | Isi penting |
| --- | --- |
| `nodes` | id, owner_id, name, location, description, sign_key, box_key, agent_version, podman_version, docker_version, limits, maintenance, last_seen_at, revoked_at |
| `enrollments` | token_hash, owner_id, expires_at, used_at |
| `servers` | id, node_id, name, description, icon, loader, game_version, build, java_vendor, java_major, runtime, startup (jsonb), properties (jsonb), desired_state, generation, status, suspended_by, eula_accepted_by, eula_accepted_at |
| `allocations` | node_id, server_id, ip (`inet`, v4/v6), port, protocol, alias, note, primary, kind (`direct`, `relay`). Unik per (node, ip, port, protocol) |
| `members` | scope (`node`/`server`), scope_id, user_id, role, granted[], revoked[] |
| `invitations` | scope, user_id, role, expires_at |
| `commands` | id, node_id, server_id, kind, payload, status, actor_id, deadline, result |
| `content` | server_id, source, project_id, version_id, file, sha, side, enabled, pinned (lockfile) |
| `content_history` | apa yang berubah, siapa, kapan |
| `backup_targets`, `backups` | tujuan (ciphertext), ukuran, status, lokasi, retensi |
| `schedules`, `schedule_runs` | cron, timezone, tugas, kebijakan terlewat |
| `database_hosts`, `databases` | ciphertext, batas jumlah |
| `players` | server_id, uuid, username, first_seen, last_seen, ip (dibatasi izin) |
| `templates` | owner_id, konfigurasi default; disalin saat membuat server |
| `listings` | owner_id, server_id opsional, alamat, deskripsi, tag, verified_at, verify_code |
| `audit_log` | actor, waktu, ip, aksi, target; append-only |

Metrik ada di ClickHouse milik `fleet`: mentah 24 jam, per 5 menit 7 hari, per jam 30 hari.

### Endpoint utama

Semua mengikuti konvensi yang ada: `problem+json`, `Idempotency-Key`, `items` + `next_cursor`.

```text
POST   /v1/nodes/enrollments           buat token
GET    /v1/nodes            PATCH|DELETE /v1/nodes/{id}
POST   /v1/nodes/{id}/diagnostics
GET    /v1/servers          POST /v1/servers          GET|PATCH|DELETE /v1/servers/{id}
POST   /v1/servers/{id}/power          {action: start|stop|restart|kill}
POST   /v1/servers/{id}/reinstall|clone|transfer|suspend|unsuspend
GET    /v1/servers/{id}/console        WebSocket
GET    /v1/servers/{id}/files?path=    PUT|POST|DELETE, /uploads, /archive, /extract
POST   /v1/servers/{id}/content/plan   pratinjau perubahan
POST   /v1/servers/{id}/content/apply  {plan_id}
GET    /v1/servers/{id}/players|worlds|backups|schedules|databases|allocations|members|metrics
GET    /v1/commands/{id}
GET    /v1/loaders                     GET /v1/loaders/{id}/versions
GET    /v1/listings         POST /v1/listings         POST /v1/listings/{id}/verify
GET    /v1/admin/fleet/...
WSS    /v1/agent                       hanya agent
```

Halaman memakai event live yang sudah ada (topik `server:{id}`) untuk status; console punya WebSocket sendiri.

## 3a. Plan dan batas

Batas berlaku per **pemilik** (pemilik node). Server yang dibagikan kepada orang lain tidak memakan jatah mereka.

| Tabel | Isi |
| --- | --- |
| `plans` | id, nama, deskripsi, `limits` (jsonb), `is_default`, aktif |
| `user_plans` | user_id, plan_id, expires_at, diberikan_oleh |

`limits`: `relay_players`, jumlah node, **server**, listing, RAM per server dan total, CPU, disk, anggota per server, jadwal, backup
tercatat, database, port tambahan, hari retensi metrik. Kosong berarti tanpa batas.

- Plan default ("Free") dibuat migrasi dengan `servers = 1`, `nodes = 1`; setelah itu **diubah admin dari web**
  (`/admin/fleet/plans`), bukan di kode. Angka lainnya juga diisi admin.
- User tanpa baris `user_plans`, atau yang sudah kedaluwarsa, memakai plan default.
- Diperiksa di `fleet` dalam transaksi yang sama dengan pembuatan (terkunci per pemilik), juga untuk clone, pindah
  kepemilikan, dan saat start. Agent menerima batas RAM/CPU/disk sebagai bagian konfigurasi server.
- Turun plan tidak menghapus apa pun: server yang melebihi jatah tidak bisa dijalankan lagi setelah dihentikan.
- Plan diperoleh lewat langganan (bagian 3b) atau diberikan admin secara manual.
- Akibat batas 1 server: jaringan proxy (Velocity + server) butuh plan.

```text
GET  /v1/me/plan                         batas dan pemakaian
GET|POST|PATCH /v1/admin/fleet/plans
PUT  /v1/admin/fleet/users/{id}/plan
```

## 3b. Langganan dengan jatuh tempo (Fase 2)

Sistem mencatat langganan dan menagih per periode; **tidak ada debit otomatis**. User membayar sendiri tiap tagihan.

- Admin mengatur harga (**USD**) dan periode per plan, jarak terbit tagihan sebelum jatuh tempo, pengingat, dan tenggang.
- Alur: tagihan terbit → notifikasi dan email → user membayar lewat PayPal (pembayaran sekali) → periode diperpanjang.
- Status: `open → paid | overdue → expired`, atau `void`. Lewat tenggang, user kembali ke Free; **data tidak dihapus**.
- Pembayaran hanya dipercaya dari webhook yang diverifikasi (`verify-webhook-signature`) atau API PayPal, dengan jumlah
  dan mata uang yang cocok; diproses idempoten. Admin bisa menandai lunas secara manual, tercatat di audit.
- Data kartu dan akun PayPal tidak pernah menyentuh ModKitsu.
- Data: `subscriptions` (user_id, plan_id, status, current_period_end), `invoices` (subscription_id, amount, currency,
  due_at, status, paypal_order_id), `payment_events` (id unik).
- Endpoint: `POST /v1/me/subscription`, `GET /v1/me/invoices`, `POST /v1/me/invoices/{id}/pay`,
  `POST /v1/billing/paypal/webhook`.
- Konfigurasi di env stack `app`: `PAYPAL_CLIENT_ID`, `PAYPAL_CLIENT_SECRET`, `PAYPAL_WEBHOOK_ID`, `PAYPAL_MODE`.
- **Lulus bila:** sandbox lengkap (tagihan, bayar, telat, kedaluwarsa, refund); webhook palsu, berulang, atau dengan
  jumlah salah tidak mengubah apa pun.

## 4. Permission

Role diberikan per node (berlaku ke semua server di node) atau per server. Izin tambahan atau pencabutan bisa per orang.
Pemilik node adalah Owner semua server di node itu.

| Permission | Owner | Admin | Operator | Viewer |
| --- | :-: | :-: | :-: | :-: |
| `console.read` | ✓ | ✓ | ✓ | ✓ |
| `console.command` | ✓ | ✓ | ✓ | |
| `power` | ✓ | ✓ | ✓ | |
| `file.read` | ✓ | ✓ | ✓ | |
| `file.write`, `file.delete` | ✓ | ✓ | | |
| `content` (mod/plugin) | ✓ | ✓ | | |
| `players` | ✓ | ✓ | ✓ | |
| `players.ip` | ✓ | ✓ | | |
| `backup.create` | ✓ | ✓ | ✓ | |
| `backup.restore`, `backup.delete`, `backup.download` | ✓ | ✓ | | |
| `database`, `schedule`, `network` | ✓ | ✓ | | |
| `startup` | ✓ | ✓ | | |
| `startup.custom` (setara eksekusi bebas) | ✓ | | | |
| `members` | ✓ | ✓ (hanya role di bawahnya) | | |
| `server.delete`, `transfer`, pindah kepemilikan, hapus node, `suspend` | ✓ | | | |

- `file.read` bisa membuka file berisi kredensial plugin, jadi Viewer tidak mendapatkannya.
- `file.write` memungkinkan menaruh JAR, sehingga praktis setara eksekusi kode di dalam sandbox server itu.
- `schedule` berisi command dan hapus file: saat disimpan dan dijalankan, izin pembuatnya diperiksa lagi.
- Admin ModKitsu (role global `admin`, wajib 2FA) boleh `suspend` dan melihat metadata, **tidak** membuka console atau file.
- Izin diperiksa di `fleet` untuk tiap request dan **tiap pesan WebSocket**. Pencabutan akses menutup stream seketika.

## 5. Threat model

| Ancaman | Pencegahan |
| --- | --- |
| Token pendaftaran bocor | sekali pakai, 10 menit, hash, node baru memicu notifikasi |
| Mengambil server orang (IDOR) | setiap query disaring lewat keanggotaan; test lintas user untuk tiap endpoint |
| Path traversal, symlink, zip slip, zip bomb | agent membuka file dengan `os.Root` Go (menolak keluar dari direktori), sebagai user server; batas jumlah, ukuran, dan rasio saat ekstrak |
| Command injection | tidak ada shell; argumen sebagai array; command console satu baris, karakter kontrol ditolak |
| WebSocket dibajak dari situs lain | periksa `Origin`, cookie `__Host-`, izin per pesan |
| SSRF lewat uji port atau listing | tolak alamat privat dan loopback; batas laju |
| XSS dari log console atau MOTD | dirender sebagai teks, kode warna diubah ke class |
| Mod/plugin jahat | dianggap eksekusi kode: hanya berjalan sebagai user server di sandbox; hash diverifikasi |
| Relay disalahgunakan atau dibanjiri | koneksi tanpa tiket diputus, batas koneksi per IP, slot per plan |
| Server menyerang server lain di node | user terpisah, `ProtectProc`, blokir metadata cloud (169.254.169.254). Jaringan lokal antar-server **tidak** sepenuhnya terisolasi di mode native |
| Penyalahgunaan sumber daya | batas resource per server, batas laju API, batas jumlah node per akun |

### Bila diretas

| Yang diretas | Dampak | Pembatas |
| --- | --- | --- |
| Control plane | bisa mengirim perintah bertipe ke semua node: mematikan, menghapus server, mengubah file, memasang JAR berbahaya | tidak bisa root atau shell; tidak bisa mengubah kebijakan lokal; tidak bisa membuat update agent palsu; rahasia S3/DB hanya ciphertext. **Tetap dampak terberat**: backup di storage user adalah jaring pengaman, sarankan versioning di bucket |
| Akun user | semua yang boleh dilakukan akun itu | 2FA wajib (lihat di bawah); notifikasi; audit; cabut sesi |
| Satu node | semua server dan data di node itu, serta rahasia yang dibuka di node itu | identitas per node, tidak bisa menyentuh node lain; cabut dari web. Data yang dikirim node dianggap tidak tepercaya |

### 2FA wajib

Berlaku untuk: mendaftarkan node, custom startup, hapus server atau node, reinstall, ubah anggota, pindah kepemilikan,
dan kredensial backup atau database. `fleet` memeriksa `Principal.MFA` di backend. User tanpa 2FA melihat penjelasan
sebelum token node dibuat, dengan tombol ke pengaturan 2FA:

> Two-factor authentication is required. Anyone who gets into your account can control your servers and your VPS,
> so turn it on to protect them.

## 6. Kelayakan teknis

### Tab autocomplete (ditunda)

Tidak dikerjakan. Console tetap punya riwayat command (panah atas/bawah, bisa dicari; baris yang cocok dengan
`login|register|password|token` tidak disimpan). Plugin/mod pendamping baru dibutuhkan untuk TPS, MSPT, dan heap di
Fase 2.

### Daftar mod cepat tanpa cache

Sekarang `services/search` sudah bertanya ke ketiga sumber secara paralel, tetapi jawaban menunggu yang paling lambat
(batas 5 detik). Perbaikannya:

| Cara | Untuk |
| --- | --- |
| Web dan launcher meminta **per sumber** (parameter `source` sudah ada) dan menampilkan yang datang dulu | tidak menunggu sumber lambat |
| Hasil yang menyusul ditambahkan di bawah; yang sudah tampil tidak bergeser | tidak ada salah klik karena daftar melompat |
| Kerangka (skeleton) dan status per sumber, dengan "coba lagi" bila satu gagal | terasa cepat, jujur |
| Cari setelah jeda ketik 250 ms; permintaan lama dibatalkan sampai ke upstream | tidak ada kerja sia-sia |
| 20 item per halaman, detail dan changelog diambil saat dibuka, ikon dimuat malas | data kecil |
| Koneksi HTTP ke upstream dipakai ulang; respons dikompres | hemat waktu jabat tangan |
| Permintaan identik yang **sedang berjalan** digabung (`singleflight`, tidak menyimpan hasil) | hemat jatah rate limit |
| Endpoint batch untuk cek update mod terpasang | bukan satu permintaan per mod |
| Daftar mod terpasang tampil dari lockfile, cek update menyusul | halaman langsung berisi |

**Target (diukur, belum terbukti):** hasil pertama ≤ 1 detik dan lengkap ≤ 3 detik pada p75. Risiko tanpa cache:
semua user berbagi jatah rate limit upstream lewat server ModKitsu; dipantau, dengan batas per user.

### Dependensi mod

| | Modrinth | CurseForge | Katalog ModKitsu |
| --- | --- | --- | --- |
| Dependensi & inkompatibilitas | ada | ada | ada |
| Sisi client/server | ada | tidak andal | ada |
| Hash | SHA-512 | SHA-1 | SHA-512 |

- Resolver di `fleet`: ambil rilis terbaru yang cocok, telusuri dependensi wajib, mundur bila bentrok, lalu tampilkan
  **pratinjau**. Mod ID dari dalam JAR (`fabric.mod.json`, `mods.toml`, `plugin.yml`) menangkap duplikat.
- Metadata tidak selalu benar, jadi setelah pasang: uji start. Gagal → tawarkan rollback dari lockfile dan tunjukkan
  mod yang disebut di crash report.
- **CurseForge** (syarat 14 Agustus 2024): data API tidak boleh di-cache atau disimpan, key tidak boleh dibagikan.
  Artinya key tetap di control plane, agent hanya menerima alamat unduhan, dan bila penulis melarang distribusi,
  user mengunduh sendiri lalu mengunggahnya. **Belum jelas apakah lockfile yang menyimpan ID dan hash melanggar
  klausul itu** — perlu jawaban tertulis dari CurseForge. Tanpa itu CurseForge ditunda.
- **Sinkron client:** mod bertanda `client`/`both` disusun jadi daftar berformat modpack; launcher memasangnya sebelum
  bergabung.

### Loader

| Keluarga | Isi | Sumber metadata |
| --- | --- | --- |
| Mojang | Vanilla (release, snapshot) | version manifest Mojang |
| PaperMC | Paper, Folia, Velocity | API `fill.papermc.io/v3`, wajib User-Agent yang menyebut kontak |
| Fork Paper | Purpur; tambahan yang terlewat: Pufferfish, Leaf, Leaves | API masing-masing |
| SpigotMC | Spigot, CraftBukkit | dibangun dengan BuildTools **di node**, tidak boleh didistribusikan ulang |
| Fabric/Quilt | Fabric, Quilt | meta resmi |
| Forge | Forge, NeoForge | maven resmi |
| Sponge | SpongeVanilla, SpongeForge, SpongeNeo | API Sponge |
| Hybrid | Mohist, Youer, Arclight | rilis masing-masing |
| Proxy | Velocity, BungeeCord; Waterfall (**end-of-life** sejak Maret 2024); tambahan: Gate | masing-masing |
| Lain | Bedrock Dedicated Server (hanya amd64); tambahan: NanoLimbo | Mojang |

Belum diverifikasi (dicek saat adapternya dibuat): status Magma dan Ketting, API Purpur/Sponge/hybrid, syarat unduh
otomatis Bedrock.

- **Adapter** per loader: `Versions()`, `Builds(version)`, `Install(dir, build)`, `Launch(spec)`, `Health(log)`.
- **Versi** tidak pernah diurai sebagai `1.x.y` (sejak 2026: `26.1`, `26.3`, …). Urutan dan tanggal dari metadata.
- **Java** dari metadata versi Mojang (26.x butuh Java 25; 1.20.5–1.21.11 Java 21). Temurin default; Zulu dan Microsoft
  opsi (Microsoft tidak punya semua versi mayor, fallback ke Temurin).
- **Label:** Beta/Eksperimental/EOL dari upstream, bisa di-override admin. **Stabil** hanya bila pasang + start lolos
  di matriks uji otomatis (butuh persetujuan EULA untuk server uji di CI).

### Listing, Rich Presence, cape

- **Listing** tanpa agent: verifikasi dengan kode di MOTD atau record DNS TXT. Server yang dikelola agent otomatis
  terverifikasi.
- **Rich Presence:** dikirim launcher lewat RPC lokal. Terverifikasi: field `details`, `state`, `timestamps`, `assets`,
  maksimal 2 tombol. **Batas karakter tidak tercantum** di halaman yang dibaca; visualizer memakai batas yang dibuktikan
  lewat uji ke client Discord. Preview diberi label "perkiraan". Alamat server tampil hanya bila pemilik mengizinkan;
  pemain bisa mematikan.
- **Cape:** PNG 64×32, masuk antrean moderasi sebelum terlihat orang lain. Hanya terlihat oleh pemain dengan mod
  ModKitsu (Fabric/Quilt/NeoForge/Forge, per versi); client vanilla tidak melihatnya, dan UI mengatakannya. Bila ada mod
  cape lain (OptiFine, CustomSkinLoader, Capes), cape resmi Mojang tetap didahulukan dan user memilih urutan sisanya.
  Pedoman Minecraft melarang **menjual** cape; halaman resminya gagal dimuat saat riset, jadi teks terbarunya wajib
  dibaca dan diputuskan oleh orang sebelum fitur ini dibuat.

## 6a. Relay (Fase 1)

Setiap server memilih cara tersambung; bisa diganti kapan saja.

| Mode | Syarat | Alamat join |
| --- | --- | --- |
| **Langsung** | IP publik dan port terbuka | IP atau domain milik user |
| **Relay** | launcher ModKitsu; server hanya membuat koneksi keluar | undangan atau kode server di launcher |

Uji port otomatis menyarankan relay bila server tidak terjangkau.

```text
Minecraft → 127.0.0.1 → launcher ══TLS + tiket══> relay <══QUIC (keluar)── agent → server di 127.0.0.1
                            │                       │ keluar ke fleet: daftar, slot, beban
                            └──── minta tiket ────> fleet (tidak dilewati data game)
```

- **Binary `modkitsu-relay`** (Go) dipasang di VPS ber-IP publik mana pun, terpisah dari server utama. Ia didaftarkan
  dari `/admin/fleet/relays` dengan token sekali pakai, punya kunci sendiri, dan menghubungi `fleet` ke luar, seperti
  agent. Admin melihat status, beban, dan versi; bisa *drain* (tidak menerima pemain baru) dan mencabut.
- **Agent** tersambung ke semua relay lewat QUIC.
- **Antar-relay:** semua relay saling terhubung dan mengukur latensi satu sama lain dan ke node. Rute pemain paling
  banyak dua relay, dipilih dari latensi terukur. Launcher dan agent memegang sesi yang bisa dilanjutkan, sehingga relay
  yang mati diganti relay lain; batasnya 30 detik.
- **Pemain wajib lewat launcher.** Launcher meminta tiket (berlaku beberapa menit, untuk satu server dan satu akun),
  membuka port lokal, dan meneruskan koneksi game ke relay lewat TLS. Tanpa tiket, relay memutus koneksi; relay
  tidak membuka port game publik. Akses diatur dengan undangan akun ModKitsu.
  **Batasnya:** launcher bersumber terbuka, jadi fork bisa meniru permintaan tiket. Yang dijamin adalah akun ModKitsu
  yang diundang, bukan aplikasi aslinya.
- **Load balancing:** `fleet` menyertakan daftar relay sehat di dalam tiket, yang paling ringan lebih dulu; launcher
  mencoba berikutnya bila gagal. Agent ada di semua relay, sehingga relay mana pun bisa melayani. Tidak perlu DNS per
  server.
- **Batas pemain:** `relay_players` di plan, default Free **10** pemain bersamaan per pemilik, diubah admin dari web.
  Saat login, relay meminta slot ke `fleet` sehingga batas berlaku lintas relay; ping daftar server tidak dihitung.
  Penuh → pemain mendapat pesan yang jelas. Bila `fleet` mati, relay memakai hitungan lokalnya.
- **IP asli pemain:** dikirim dengan PROXY protocol ke software yang mendukung (misalnya Paper, Velocity). Selain itu
  server melihat alamat lokal, dan UI mengatakannya.
- **Privasi:** jalur launcher–relay dan agent–relay terenkripsi. Relay meneruskan protokol Minecraft apa adanya; server `online-mode`
  terenkripsi ujung ke ujung, server offline tidak, dan UI memperingatkannya (termasuk risiko pemalsuan nama).
- **Data:** `relays` (kunci publik, negara, IP, kapasitas, drain, last_seen), `relay_tickets` (server_id, user_id, expires_at),
  `relay_slots` (server_id, relay_id, pemain, sejak); `allocations.kind` menjadi `direct` atau `relay`.
- **Bila diretas:** relay bisa membaca lalu lintas server offline dan memutus atau membelokkan pemain, tetapi tidak
  bisa mengirim perintah ke node. Cabut dari web.
- **DDoS:** serangan mengenai relay, bukan situs; mitigasi ada di `design.md`, dan jaringan provider tetap menentukan.
- **Belum termasuk:** Bedrock (UDP).
- **Lulus bila:** server di balik CGNAT bisa dimasuki tanpa membuka port; relay bisa dimatikan per server; pemain
  ke-11 ditolak di akun gratis walau lewat relay berbeda; mematikan satu dari dua relay hanya menjeda permainan.

## 6b. Control plane di launcher

Launcher menampilkan server dan node yang sama dengan web: status, power, console, file, anggota. API-nya sama
(`/v1`), dengan sesi launcher yang sudah ada, sehingga izin, 2FA, dan audit berlaku sama. Komponen Svelte dibuat sekali
di `web/` dan dipakai `launcher/ui`; panggilan jaringannya lewat `launcher/core`. Mendaftarkan node tetap memberi satu
perintah untuk dijalankan di VPS. Masuk Fase 1.

## 7. Rencana bertahap

Setiap tahap: test lebih dulu, dan tidak dianggap selesai tanpa dijalankan di VPS sungguhan.

### Fase 0: pembuktian (spike, dibuang setelahnya)

- Relay: tiket dari launcher, QUIC keluar dari jaringan CGNAT, pindah ke relay kedua saat yang pertama mati.
- Console stdin/journald, start/stop/kill, dan batas resource di native, Podman rootless, dan Docker, pada Ubuntu
  22.04, 24.04, dan Debian 13.
- **Lulus bila:** ketiganya terbukti, atau keterbatasannya tertulis dan disetujui.

**Hasil spike (2026-12-30)**

- Native (systemd 259, WSL Ubuntu, unit milik user): input lewat `ListenFIFO` tetap terbuka setelah banyak penulis,
  `ExecStop` menghentikan dengan rapi, `MemoryMax`/`CPUQuota`/`TasksMax` berlaku, auto restart jalan.
  `StartLimitBurst`/`StartLimitIntervalSec` ditulis di `[Unit]`.
- Docker 29 (sandbox Debian): stdin, `--memory`, `--pids-limit`, `--user`, `docker stop` jalan. Di sandbox, mematikan
  klien `docker run` ikut menghapus container; unit tetap memakai `ExecStop=docker stop`.
- Belum diuji: Podman rootless, Ubuntu 22.04/24.04, Debian 13, dan relay dari jaringan CGNAT sungguhan.

### Fase 1: node, server, console, file, role dasar, listing

Dikerjakan berurutan per bagian, **dirilis sekaligus** setelah semuanya lulus. Sebelum itu fitur tertutup di balik
saklar admin, sehingga `main` tetap bisa di-deploy.

| Bagian | Lulus bila |
| --- | --- |
| 1a. `fleet` + listing | listing bisa dibuat, diverifikasi, dihapus tanpa agent; akses lintas user ditolak |
| 1b. Agent | pasang satu perintah; token tidak bisa dipakai dua kali; node tampil online ≤ 10 detik; tidak ada port masuk baru; cabut memutus ≤ 5 detik; update dengan tanda tangan salah ditolak; rollback teruji |
| 1c. Siklus server | Vanilla, Paper, Fabric dibuat, EULA disetujui eksplisit, start/stop/restart/kill/reinstall/hapus, **rangkaian acceptance test yang sama lulus di native, Podman, dan Docker**; control plane dimatikan → server tetap jalan |
| 1d. Console | baris baru tampil ≤ 1 detik; reconnect otomatis; auto-scroll berhenti saat scroll ke atas; riwayat command; crash, OOM, gagal start terdeteksi; auto restart berhenti setelah batas |
| 1e. File | semua operasi file manager (termasuk editor, ZIP, progres); test traversal, symlink, zip slip, zip bomb ditolak |
| 1f. Role | matriks bagian 4 diuji per sel; batas plan ditegakkan juga saat dua permintaan bersamaan; aksi berbahaya tanpa 2FA ditolak; cabut akses memutus console seketika; semua aksi tulis ada di audit |
| 1g. Dashboard | status, CPU/RAM/disk/jaringan terkini, quick action; notifikasi crash, node offline, instalasi selesai |
| 1h. Launcher | semua aksi 1a–1g bisa dilakukan dari launcher di Windows, Linux, dan macOS; izin ditolak sama seperti di web |
| 1i. Relay | kriteria di bagian 6a; dikerjakan setelah 1c |

### Fase 2

| Bagian | Lulus bila |
| --- | --- |
| Langganan dan tagihan | kriteria di bagian 3b |
| Semua loader | adapter lolos matriks uji; label benar |
| Mod dan plugin | pratinjau dependensi dan konflik; hash salah ditolak; rollback setelah gagal start |
| Pemain dan world | daftar, riwayat, kick/ban/whitelist/OP; IP tersembunyi tanpa izin |
| Backup | konsisten (flush dan `save-off`, `save-on` tetap dijalankan saat gagal); restore teruji; S3 langsung dari node |
| Schedule | jalan saat control plane mati; terlewat: default **dilewati**, backup dijalankan sekali saat menyala |
| Monitoring | TPS/MSPT/heap (lewat plugin/mod pendamping), retensi 30 hari, alert |

### Fase 3

Database milik user, clone, transfer antar-node (lewat S3 user atau dialirkan), modpack, Rich Presence, cape, admin
tingkat lanjut. 

### Fitur permintaan yang belum disebut di atas

| Fitur | Rancangan | Tahap |
| --- | --- | --- |
| Ganti versi server | peringatan risiko world (downgrade diberi konfirmasi kedua), tawaran backup, dicatat di `content_history` | 1c (tanpa backup), 2 |
| Startup dan `server.properties` | form dan mode teks, divalidasi di `fleet` dan agent (RAM terhadap batas node, JAR di dalam direktori) | 1c |
| Icon, MOTD, resource pack, template default | template disalin saat membuat server, tidak pernah mengubah server lama | 1c |
| Image Podman/Docker pilihan | hanya muncul bila kebijakan lokal node mengizinkan | 1c |
| Diagnostik dan activity log node | perintah `diagnose` (versi, cgroup, disk, koneksi); log dari `audit_log` dan `commands` | 1b |
| Uji keterjangkauan port | `fleet` mencoba koneksi ke IP publik node (TCP; Bedrock lewat ping UDP) | 1c |
| Server yang dibagikan | tampil di overview yang sama, ditandai pemiliknya | 1f |
| World | pilih aktif, unggah, unduh, hapus, ukuran | 2 |
| Database | user per database dengan hak hanya pada database itu, rotasi password, batas per server | 3 |
| Admin ModKitsu | ringkasan, user, node, server, suspend, versi agent, status loader, audit | 1b (dasar), 2 |
| Cape untuk pemain di server | pemilik server memberi per UUID; UUID offline berbeda dari UUID Mojang dan UI menjelaskannya | 3 |
| Variabel Rich Presence | `{server_name}`, `{players}`, `{max_players}`, `{version}`, diisi launcher dari ping server | 3 |

## 8. Asumsi, risiko, pertanyaan

**Asumsi:** satu user mengelola sedikit node (< 20); node punya IP publik; hanya Linux; web butuh JavaScript untuk
console dan file (halaman lain tetap jalan tanpa JavaScript).

**Risiko**

| Risiko | Tindakan |
| --- | --- |
| Bandwidth dan DDoS relay ditanggung ModKitsu | batas pemain per plan, relay terpisah, ukur biaya saat beta |
| Agent hanya Linux | Windows lewat WSL2; macOS menyusul |
| Lingkupnya sangat besar, dan dirilis sekaligus: lama tanpa umpan balik user | saklar admin; uji sendiri di VPS sungguhan tiap bagian |
| Tiga runtime berarti tiga kali uji | satu jalur systemd, satu rangkaian test |
| Server produksi ModKitsu kekurangan RAM | ukur `fleet` + metrik sebelum menambah; batasi node saat beta |
| Agent berjalan dengan hak root (helper) di VPS orang | helper sekecil mungkin, audit keamanan sebelum beta publik |
| Syarat CurseForge | tanpa cache hasil; lockfile dianggap boleh (keputusan pemilik) |
| Mendukung semua loader = beban pemeliharaan tetap | matriks uji otomatis; yang gagal turun label |
| Tanggung jawab atas listing dan cape | moderasi dan laporan dari awal |

**Terjawab pemilik (2026-12-30)**

1. Plan menjual **layanan** ModKitsu (kuota server dan relay), bukan item atau keuntungan di dalam Minecraft.
2. Akun PayPal Business pemilik bisa menerima pembayaran.

Tidak ada pertanyaan yang masih terbuka.

## Sumber

- [Minecraft Server Management Protocol](https://minecraft.wiki/w/Minecraft_Server_Management_Protocol)
- [PaperMC downloads service](https://docs.papermc.io/misc/downloads-service/) · [berita PaperMC (Waterfall)](https://papermc.io/news)
- [Syarat API CurseForge](https://support.curseforge.com/support/solutions/articles/9000207405-curse-forge-3rd-party-api-terms-and-conditions)
- [Discord RPC](https://docs.discord.com/developers/topics/rpc) · [Rich Presence](https://docs.discord.com/developers/rich-presence/using-with-the-discord-social-sdk)
- [Minecraft Usage Guidelines](https://www.minecraft.net/en-us/usage-guidelines) (hanya cuplikan hasil pencarian)
