# Tahap 21: ModKitsu Launcher

Status: **semua tahap sudah dibuat** di `launcher/`, belum dirilis. Yang berbeda dari rencana dan yang belum diuji ada di
bagian 12. Lisensi tetap diperiksa (bagian 3), dan Luanti tidak ikut rilis pertama.

Launcher desktop untuk Minecraft: Java Edition yang terhubung dengan modkitsu.my.id, ditulis dengan Rust,
untuk Windows, macOS, dan Linux. Ini "ModKitsu App" di roadmap [design.md](../design.md).

## 1. Ringkasan permintaan

| Permintaan | Rencana |
| --- | --- |
| Terhubung dengan website | Ya: akun, pencarian, koleksi, modpack, notifikasi, tombol "Install" di web |
| Pemilik lisensi Java | Ya, lewat login Microsoft resmi |
| Pemilik lisensi Bedrock | Sebagian: deteksi dan buka game yang sudah terpasang, hanya di Windows (bagian 4) |
| Tanpa lisensi, seperti TLauncher | **Tidak untuk game penuh.** Ada penggantinya (bagian 3) |
| Nickname rebutan dan unik | Ya, untuk nickname ModKitsu |
| Skin diatur di web dan launcher | Ya |
| Rust | Ya, seluruh logika launcher |
| Ringan dan sebagus web | Tauri 2 dengan komponen Svelte dari web |
| Semua versi, stabil dan beta | Ya, semua yang ada di daftar resmi Mojang |
| Berbagai mod loader | Fabric, Quilt, Forge, NeoForge, lalu loader lama |
| Unduhan cepat | Ya (bagian 7) |
| Aman dan mudah | Ya (bagian 8 dan 9) |

## 2. Yang dibuat

- **Instance:** beberapa instalasi terpisah, masing-masing dengan versi, loader, mod, dunia, dan pengaturan sendiri.
- **Jelajah ModKitsu:** cari mod, modpack, resource pack, shader, dan data pack, lalu pasang satu klik beserta dependensinya.
- **Pembaruan mod** dengan daftar perubahan, dan kembali ke versi sebelumnya bila bermasalah.
- **Modpack:** pasang format `modkitsu.modpack.v1`, impor `.mrpack`, dan ekspor instance.
- **Java otomatis:** pengguna tidak perlu memasang Java sendiri.
- **Skin:** galeri, pratinjau 3D, editor, model lebar atau ramping.
- **Log dan bantuan crash:** pesan yang menyebut mod penyebab bila bisa dikenali.
- **Tampilan:** terang, gelap, musim, dan maskot yang sama dengan web. Bahasa Inggris dulu, teks disiapkan untuk diterjemahkan.

## 3. Pemain tanpa lisensi

Launcher **tidak** akan mengunduh dan menjalankan game Java penuh untuk orang yang belum membelinya, dan tidak
menyediakan server login pengganti untuk melewati pemeriksaan lisensi. Itu memberi akses ke game berbayar tanpa
izin pemiliknya. Dampaknya juga ke ModKitsu: login Microsoft butuh persetujuan Mojang per aplikasi, dan izin itu,
domain, serta repo GitHub bisa dicabut, sehingga pemain berlisensi ikut dirugikan.

Yang tetap didapat pemain tanpa lisensi:

| Fitur | Tanpa lisensi | Lisensi Java |
| --- | --- | --- |
| Akun dan nickname ModKitsu yang unik | Ya | Ya |
| Membuat dan menyimpan skin | Ya | Ya |
| Jelajah, koleksi, menyusun modpack dan instance | Ya | Ya |
| Mode demo resmi Minecraft | Ya, bila Mojang menyetujui pemakaiannya di launcher ini | Tidak perlu |
| Game penuh, mod, dan multiplayer | Setelah membeli; instance yang disusun langsung siap dipakai | Ya |
| Bermain tanpa internet | - | Ya, setelah lisensi pernah diperiksa di komputer itu |
| Bermain offline dengan nama dari ModKitsu | - | Ya, di samping akun Microsoft pemilik game |

**Bermain offline** (singleplayer, LAN, dan server `online-mode=false`): satu akun ModKitsu punya tepat satu nama, yang
dipilih server dan ditandatangani sebagai izin berbatas waktu (*lease*). Izin itu menyatakan siapa pemainnya di
ModKitsu, bukan lisensi game. Launcher menolak menjalankan game bila izin habis, milik akun lain, atau tanda tangannya
salah, sampai pemain menyinkronkan ulang. Kontrak dengan server: [README launcher](../../launcher/README.md#playing-offline).

**Opsional:** dukungan Luanti, game voxel open source gratis dengan mod sendiri. Ini memberi pemain tanpa lisensi
game yang benar-benar bisa dimainkan. Mod Minecraft tidak berjalan di sana, dan ini memperluas cakupan produk.

## 4. Bedrock

- **Windows:** bila Minecraft Bedrock terpasang, launcher menampilkannya dan membukanya. Pemeriksaan lisensi tetap dilakukan oleh game dan Microsoft.
- **Memilih versi Bedrock tidak didukung:** saya belum menemukan cara resmi bagi launcher pihak ketiga.
- **Linux dan macOS:** tidak ada Bedrock resmi untuk keduanya, jadi tombolnya tidak ditampilkan.
- **Mod Java tidak berjalan di Bedrock.** Launcher menyatakannya dengan jelas.
- **Perlu diuji dulu:** Bedrock di Windows pindah dari UWP ke GDK sejak 1.21.120. Cara membukanya dari aplikasi lain harus dicoba di komputer sungguhan.

design.md menyebut game selain Java Edition di luar cakupan. Tombol Bedrock ini perlu persetujuan Anda (bagian 13).

## 5. Akun, nickname, dan skin

### Dua identitas yang berbeda

- **Akun ModKitsu:** untuk website, koleksi, skin, dan nickname. Berlaku untuk semua orang.
- **Akun Minecraft:** login Microsoft untuk bermain. Bisa lebih dari satu, dan disimpan hanya di komputer pengguna.

### Nickname

- Siapa cepat dia dapat. Memakai `username` yang sudah ada, yang sudah unik tanpa membedakan huruf besar dan kecil.
- Pendaftaran bersamaan diputuskan oleh indeks unik di database, jadi tidak mungkin ada dua pemenang.
- Ditambah: cek ketersediaan saat mengetik, daftar nama terlarang, batas ganti nama, dan masa tunggu sebelum nama lama bisa diambil orang lain.
- **Nama di dalam server Minecraft tetap nama dari Mojang.** Nickname ModKitsu tampil di web dan launcher.

### Masuk ke ModKitsu dari launcher

Launcher membuka browser, pengguna masuk seperti biasa, lalu browser kembali ke launcher (alamat loopback, PKCE).
Launcher tidak pernah melihat kata sandi. Sesinya muncul di "Where you are signed in" dan bisa diakhiri dari web.

### Skin

- Unggah PNG 64x64 atau 64x32, pilih model, dan simpan beberapa skin. Server memeriksa ukuran dan menghapus metadata.
- Editor dan pratinjau 3D dibuat sekali sebagai komponen Svelte, dipakai di web dan launcher.
- Skin yang dipilih disimpan di ModKitsu. **Launcher** yang memasangnya ke profil Minecraft lewat API resmi, sehingga terlihat di semua server. Server ModKitsu tidak pernah menerima token Minecraft.
- Akibatnya, skin yang diganti di web baru terlihat di game setelah launcher dibuka.
- Pemain tanpa lisensi melihat skin di profil ModKitsu. Untuk Bedrock, skin bisa disimpan sebagai PNG lalu diimpor di dalam game.
- Skin publik bisa dilaporkan lewat moderasi yang sudah ada.

## 6. Arsitektur

```text
launcher/
  core/     pustaka Rust: versi, unduhan, Java, loader, instance, login, menjalankan game
  app/      aplikasi Tauri 2: jendela, izin, pembaruan diri
  ui/       Svelte 5, memakai warna, ikon, dan komponen dari web/
```

| Pilihan UI | Kelebihan | Kekurangan | Keputusan |
| --- | --- | --- | --- |
| Tauri 2 dan Svelte | Tampilan sama dengan web, komponen dipakai ulang, tanpa membawa Chromium | Memakai webview sistem, sehingga perlu diuji di tiap OS | **Disarankan** |
| Rust murni (Iced, Slint) | Tanpa webview | Semua tampilan dan aksesibilitas dibuat ulang dan berbeda dari web | Tidak |
| Electron | Tampilan seragam | Paling berat dan bukan Rust | Tidak |

- Semua logika ada di `core`, dan `ui` hanya menampilkan. `core` bisa diuji tanpa jendela.
- Data disimpan sebagai berkas JSON per instance. Database lokal baru ditambah bila terbukti perlu.
- Jendela launcher ditutup atau disembunyikan saat game berjalan, agar RAM dipakai game.

### Perubahan di server

Tidak ada service baru.

| Service | Perubahan |
| --- | --- |
| identity | Login launcher (PKCE), aturan nickname, penyimpanan skin |
| catalog | Mencari pembaruan banyak mod sekaligus dan menyelesaikan dependensi |
| web | Halaman unduh launcher, editor skin, tombol "Install in launcher" (`modkitsu://`) |
| moderation | Laporan untuk skin |

## 7. Unduhan cepat

1. **Jangan unduh dua kali.** Berkas disimpan sekali menurut hash dan dipakai semua instance lewat reflink atau hardlink, atau salinan bila disk tidak mendukung. Berkas yang mungkin diubah game selalu disalin.
2. **Pakai yang sudah ada.** Aset dan pustaka dari folder `.minecraft` resmi dipakai ulang setelah hash-nya cocok.
3. **Paralel yang menyesuaikan diri.** Mulai dari beberapa unduhan, naik selama kecepatan bertambah, turun saat ada galat atau pembatasan.
4. **HTTP/2 dan koneksi yang dipakai ulang** untuk ribuan berkas aset kecil.
5. **Berkas besar dipecah** menjadi beberapa bagian bila server mendukung `Range`.
6. **Bisa dilanjutkan** setelah koneksi putus atau launcher ditutup.
7. **Hash dihitung sambil mengunduh**, jadi tidak ada pembacaan ulang.
8. **Tanya sekaligus.** Info puluhan mod diambil dalam satu permintaan.
9. **Urutan cerdas.** Java, game, loader, dan mod diunduh bersamaan. Pemasangan loader dimulai begitu bahannya lengkap.
10. **Unduh lebih awal** pembaruan instance favorit. Mati saat koneksi berbayar per kuota, dan bisa dimatikan.

Berkas game selalu diambil dari server resmi Mojang, dan loader dari server proyeknya. ModKitsu tidak menyalin ulang
berkas game. Kecepatan akhirnya tetap dibatasi internet pengguna dan server asal.

## 8. Versi, Java, dan loader

Daftar resmi Mojang hari ini berisi 936 versi: 105 rilis, 770 snapshot, 26 beta lama, dan 35 alpha lama. Daftar dibaca
langsung, jadi versi baru muncul tanpa memperbarui launcher.

| Loader | Tahap |
| --- | --- |
| Vanilla, Fabric, Quilt | Pertama |
| NeoForge, Forge (termasuk pemasang lama) | Kedua |
| LiteLoader, Rift, dan loader untuk versi sangat lama | Terakhir, sesuai kebutuhan |

Tidak setiap loader tersedia untuk setiap versi. Launcher hanya menawarkan pasangan yang memang ada.

| Sistem | Dukungan |
| --- | --- |
| Windows x64, Linux x64, macOS Apple Silicon dan Intel | Penuh |
| Windows ARM | Mojang tidak menyediakan Java lama untuk ARM; versi lama memakai emulasi x64 |
| Apple Silicon dengan versi lama | Java lama hanya ada untuk Intel, jadi butuh Rosetta |
| Linux ARM | Mojang tidak menyediakan Java; belum dijanjikan |

"Didukung" berarti versinya bisa dipasang dan dijalankan. Bug lama di dalam game sendiri tidak diperbaiki launcher.

## 9. Keamanan

- **Setiap berkas diperiksa hash-nya** sebelum dipakai: SHA-512 untuk ModKitsu, hash resmi untuk Mojang. Loader memakai checksum yang diterbitkan proyeknya; bila tidak ada, hanya HTTPS yang melindungi, dan ini dicatat.
- **Token di penyimpanan rahasia OS:** Credential Manager, Keychain, atau Secret Service. Bila di Linux tidak tersedia, pengguna harus masuk lagi setiap kali.
- **Token tidak pernah masuk log** atau laporan crash.
- **UI tanpa hak berlebih:** hanya perintah Rust yang didaftarkan yang bisa dipanggil, dengan CSP ketat dan tanpa skrip dari internet.
- **Arsip diperiksa:** jalur keluar folder, symlink, dan zip bomb ditolak.
- **Tautan `modkitsu://` selalu minta konfirmasi** dan hanya bisa menunjuk proyek ModKitsu.
- **Pembaruan launcher bertanda tangan**, dan versi yang lebih lama ditolak.
- **Mod yang belakangan diblokir** ditandai di instance sebelum game dibuka.
- **Batasnya:** mod berjalan dengan hak penuh pengguna. Pemindaian mengurangi risiko, tetapi tidak menjamin sebuah mod aman.

## 10. Mudah digunakan

- Pertama kali dibuka: masuk, pilih versi atau modpack, lalu Play. Sisanya punya nilai bawaan yang baik.
- Satu tombol utama yang berubah sesuai keadaan: Install, Update, Play, Stop.
- Kemajuan unduhan menampilkan ukuran, kecepatan, dan tombol batal.
- RAM disarankan dari kapasitas komputer dan jumlah mod.
- Salinan cadangan dunia dibuat sebelum versi Minecraft diganti.
- Seluruh fungsi bisa dipakai dengan keyboard dan pembaca layar, seperti di web.

## 11. Target yang diukur

Angka ini target, bukan hasil. Setiap tahap mengukurnya di komputer nyata.

| Ukuran | Target |
| --- | --- |
| Pemasang | di bawah 20 MB |
| Terbuka sampai bisa dipakai | di bawah 2 detik |
| RAM launcher saat diam | di bawah 200 MB, termasuk webview |
| RAM saat game berjalan | di bawah 50 MB |
| Instance kedua dengan versi sama | tanpa mengunduh ulang berkas game |
| Unduhan | minimal 85% kecepatan internet untuk berkas besar |

Hasil tahap A, 2026-12-27:

| Ukuran | Hasil |
| --- | --- |
| Pemasang | Windows 1,6 MB, deb 2,2 MB. AppImage 89 MB, karena membawa WebKitGTK: **di atas target** |
| Terbuka | Jendela tampil dalam 0,4 detik di Windows |
| RAM saat diam | Windows 239 MB privat, 7 MB di antaranya milik launcher dan sisanya WebView2; Linux 390 MB dengan gambar tanpa GPU: **di atas target** |

Hasil akhir, 2026-12-27, dengan aplikasi yang sudah lengkap:

| Ukuran | Hasil |
| --- | --- |
| Pemasang | Windows 2,8 MB, deb 3,7 MB (termasuk teks lisensi 557 komponen). AppImage 95 MB: **di atas target** |
| Terbuka | 0,5 sampai 0,6 detik di Windows |
| RAM saat diam | Windows 211 MB, 7 MB di antaranya milik launcher; Linux 364 MB tanpa GPU: **di atas target** |
| Pasang game | Fabric 26.4.1, 695 MB, sekitar 9 detik pada koneksi 78 MB/detik |

## 12. Tahap pengerjaan

Setiap tahap menghasilkan sesuatu yang bisa dicoba, dengan tes ditulis lebih dulu.

- [x] **A. Fondasi:** proyek Rust, jendela Tauri dengan desain web, build untuk tiga OS.
- [x] **B. Unduhan:** penyimpanan menurut hash, paralel, lanjut setelah putus, pengukuran kecepatan.
- [x] **C. Vanilla:** semua versi, Java otomatis, login Microsoft, Play, log.
- [x] **D. Loader dan instance:** Fabric dan Quilt, lalu NeoForge dan Forge.
- [x] **E. Terhubung ModKitsu:** masuk, jelajah, pasang, dependensi, pembaruan, tombol di web.
- [x] **F. Modpack:** pasang, impor `.mrpack`, ekspor, cadangan dunia.
- [x] **G. Nickname dan skin:** aturan nama, galeri, editor, pratinjau 3D, sinkronisasi.
- [x] **H. Bedrock di Windows:** percobaan dulu, lalu tombol buka.
- [x] **I. Rilis:** pembaruan otomatis, tanda tangan, halaman unduh, uji di tiga OS.

Berbeda dari rencana:

- **Modrinth dan CurseForge ikut menjadi sumber isi** (CurseForge diminta 2026-12-27), karena katalog ModKitsu masih kosong. Lihat "Tiga sumber" di bawah.
- **Forge:** pemasangnya meminta agar unduhannya tidak diotomatiskan karena iklan membiayai proyeknya. Launcher tetap memasangnya dan menampilkan tautan dukungan Forge. Keputusan akhirnya di tangan pemilik proyek.
- **Mode demo tidak ditawarkan:** tanpa lisensi, game tidak dijalankan.
- Tidak dibuat: cek nickname saat mengetik, laporan skin lewat moderasi, memakai ulang berkas dari `.minecraft`, unduhan berkas besar yang dipecah, mengunduh pembaruan lebih awal, memperbarui modpack di tempat, LiteLoader dan Rift.
- **Nickname diganti paling cepat seminggu sekali** (diminta 2026-12-27). Kembali ke nama lama sendiri selalu boleh, dan nama lama ditahan 30 hari.
- **Akun ModKitsu adalah identitas utama di launcher.** Akun Microsoft hanya diminta untuk Play.
- **Fitur web dibuat sebagai halaman launcher sendiri** (diminta 2026-12-27, menggantikan jendela situs di v0.7.0). Lihat "Halaman akun" di bawah.
- **Pemasang Windows dibuat sendiri**, dengan aturan yang wajib dicentang. Lihat "Pemasang Windows" di bawah.
- `modkitsu://project/<slug>` hanya membuka halaman proyek di launcher; memasang tetap ditekan sendiri.
- Waktu bermain tidak dihitung bila launcher ditutup saat game berjalan.

Tiga sumber, satu kartu:

- **Pencarian ada di backend**, di service `search` (`/v1/content/...`). Launcher hanya bertanya ke ModKitsu; hanya berkas dan gambarnya yang diunduh langsung dari situs asalnya.
- **Mod yang sama tampil sekali** dengan semua sumbernya. Dianggap sama bila namanya sama **dan** pembuat atau pemilik akun kodenya sama. Nama saja tidak cukup: dari 131 pasang bernama sama, sekitar 20 adalah karya orang lain. Mod yang nama pembuatnya berbeda jauh antar situs tetap bisa tampil dua kali, dan pembuat berbeda dengan awal nama yang mirip bisa tergabung.
- **Satu mod tidak terpasang dua kali.** Dependensi yang sudah ada dari situs lain dipakai, dan memasang dari situs lain mengganti berkasnya.
- **Kunci CurseForge** diisi di server sebagai `CURSEFORGE_API_KEY`, tidak pernah di launcher. Tanpa kunci, CurseForge dilewati. Jawaban CurseForge tidak disimpan, sesuai ketentuannya.
- Batasnya: modpack CurseForge tidak dicari (formatnya berbeda), berkas yang ditambah sendiri tidak dikenali sebagai milik CurseForge, dan mod yang pembuatnya melarang unduhan pihak ketiga harus diunduh dari halamannya. Modrinth membatasi 300 permintaan per menit untuk seluruh server, dan CurseForge mengumumkan bahwa unduhan juga akan membutuhkan kunci.

Halaman akun:

- Halaman akun di launcher adalah halaman web yang sama, dibangun ke dalam launcher: perpustakaan, koleksi, inbox, profil, proyek, versi, tim, organisasi, pendapatan, dan pengaturan. `ui/src/kit` menggantikan SvelteKit dan menjalankan berkas di `web/src/routes`, sehingga perubahan di web ikut masuk ke launcher berikutnya.
- Akun dengan verifikasi dua langkah memasukkan kodenya di launcher.
- Discover memakai komponen dan susunan yang sama dengan pencarian di web, dengan semua jenis isi. Plugin dan data pack diunduh ke folder pilihan sendiri, karena bukan untuk instance.
- Tema musim mengikuti pilihan administrator di web, paling lambat 5 menit kemudian atau saat jendela launcher dibuka lagi.
- Akun yang aktif dipilih di sidebar: akun ModKitsu atau salah satu akun Microsoft. Play tetap membutuhkan akun Microsoft yang memiliki Java Edition; bila yang aktif akun ModKitsu, launcher bertanya siapa yang bermain.
- Halaman tidak pernah memegang sesi. Sesi disimpan di penyimpanan rahasia sistem, dan halaman hanya bisa meminta hal dari daftar tertutup (`ALLOWED` di `core/src/modkitsu.rs`).
- Masih dibuka di browser: administrasi, moderasi, menautkan akun lain, dan unduhan data pribadi.
- Launcher 0.7 menyimpan sesinya di tempat lain, jadi orang masuk ke ModKitsu sekali lagi setelah memperbarui.

Cape dan pembaruan, sesudahnya:

- Untuk saat ini hanya cape bawaan ModKitsu yang bisa dipakai; unggah cape dimatikan di halaman dan di server. Cape terlihat di model 3D dan di profil di atas skin yang dipakai. Disimpan di tabel skin dengan penanda `cape`. Launcher lama tetap melihat daftar skinnya saja.
- Di dalam game hanya cape pemberian Mojang yang terlihat. Launcher menampilkannya untuk akun Microsoft yang aktif dan menggantinya lewat API profil Mojang. Bentuk API ini diambil dari dokumentasi pihak ketiga dan baru diuji dengan server tiruan.
- Agar cape dan skin ModKitsu terlihat di dalam game oleh pemain lain, dibutuhkan mod klien (bagian 14). TLauncher juga begitu: modnya mengambil skin dari server TLauncher menurut nama pemain, sehingga hanya terlihat oleh pemain yang memakai mod itu.
- Launcher memasang versi baru saat dibuka, kecuali "Update by itself" dimatikan di Settings; tombol di sidebar lalu memasangnya tanpa membuka browser. Keduanya butuh kunci tanda tangan di GitHub (launcher/README.md). Tanpa kunci, tombol itu tetap membuka halaman unduh.

Tampilan, sesudahnya:

- Title bar digambar oleh halaman (`ui/src/Bar.svelte`) di Windows dan Linux. Di macOS tiga tombol sistem tetap ada, di atas halaman. Snap layout Windows 11 tidak muncul di atas tombol maximise; Win+Z dan menyeret ke tepi layar tetap bisa. Saat dialog terbuka, title bar baru bisa dipakai setelah dialognya ditutup.
- Gambar instance pilihan orang disimpan di `instance.json` sebagai PNG 160x160 dan tidak ikut diekspor.
- Maskot berjalan di tepi bawah jendela dan bisa dimatikan di Settings. Gambarnya sama dengan di web dan ikut di dalam launcher.
- 64 skin gratis di `web/src/lib/skin/free.json` berlisensi CC0, diambil dari basis data skin Luanti (skinsdb.terraqueststudios.net). Lisensinya menurut pernyataan pengunggah di sana. Skin yang meniru tokoh, merek, atau orang nyata tidak diambil. Steve dan Alex diambil langsung dari server Mojang saat halaman skin dibuka dan tidak disimpan di repo.

Pemasang Windows:

- Pemasang tetap berkas NSIS dari Tauri, sehingga pembaruan otomatis tidak berubah. Saat dibuka, ia menampilkan jendela launcher sendiri (`--setup`), lalu memasang tanpa bertanya lagi.
- Tombol Install baru aktif setelah aturan dicentang, dan program menolak memasang tanpa itu.
- Tanpa WebView2, halaman NSIS yang tampil, juga dengan centang.
- Teks aturannya masih draf yang belum diperiksa ahli hukum. Pemilik proyek yang memutuskan.

Diuji sungguhan di sandbox dan di satu komputer Windows 11:

- Ketiga sumber dengan API asli: Sodium dari Modrinth, lalu Reese's Sodium Options, JourneyMap, dan Mod Menu dari CurseForge beserta dependensinya, tanpa berkas ganda; Mod Menu lalu diganti ke versi Modrinth. Pencarian gabungan 0,7 sampai 1,2 detik.

- Aplikasi Linux dipakai dengan mouse: membuat instance, mencari mod, memasang Iris beserta Sodium. Tanpa akun, Play menolak.
- Pembaruan otomatis: 0.1.0 menjadi 0.2.0 dan terbuka kembali; berkas rusak dan nomor versi palsu ditolak; versi lama tidak ditawarkan.
- `core` dengan server ModKitsu sungguhan: masuk, simpan, pakai, dan hapus skin, lalu keluar.

Belum diuji: login dengan akun berlisensi, bermain sampai masuk dunia, Bedrock, macOS, pemasang Windows, pembaruan di
Windows dan macOS, dan workflow rilisnya di GitHub.

Pengujian: `core` diuji dengan server tiruan, termasuk koneksi putus dan berkas rusak. UI diuji dengan Playwright.
Perintah menjalankan game diperiksa untuk semua 936 versi, dan sebagian versi dari tiap zaman dijalankan sungguhan.
Yang tidak bisa saya uji sendiri: login dengan akun Minecraft berlisensi, Mac fisik, dan Bedrock.

## 13. Yang perlu Anda putuskan atau siapkan

**Keputusan**

1. Tanpa lisensi mengikuti bagian 3 (demo resmi dan semua fitur selain bermain penuh)?
2. Luanti ditambahkan atau tidak? Saran: tidak pada rilis pertama.
3. Bedrock sebatas membuka game di Windows? Ini menambah cakupan design.md.
4. Tauri 2 sebagai UI?

**Disiapkan oleh Anda**

| Hal | Kenapa | Kapan |
| --- | --- | --- |
| Akun Minecraft Java berlisensi untuk uji coba | Menguji login dan bermain | Tahap C |
| Apple Developer Program (berbayar) | Tanpa ini macOS memperingatkan atau memblokir launcher | Tahap I |
| Sertifikat tanda tangan Windows (berbayar) | Tanpa ini SmartScreen memberi peringatan | Tahap I |

## 14. Roadmap berikutnya: ModKitsu Verify

Dikerjakan setelah launcher selesai. Diminta pada 2026-12-27.

**Masalah:** server dengan `online-mode=false` tidak memeriksa siapa yang masuk, sehingga siapa pun bisa memakai
nama orang lain. Plugin login biasa menutupnya dengan kata sandi yang harus diketik setiap kali.

**Hasil:** pemain memasang mod lalu bermain, tanpa kata sandi dan tanpa pengaturan. Pemilik server memasang plugin.

| Bagian | Bentuk |
| --- | --- |
| Pemain | Mod untuk Fabric, Quilt, NeoForge, dan Forge; bisa dipasang otomatis oleh launcher |
| Server | Plugin Paper dan Velocity, serta mod server untuk loader yang sama |
| ModKitsu | API yang menerbitkan izin masuk sekali pakai |

Alurnya:

1. Server mengirim kode acak saat pemain masuk.
2. Mod meminta izin masuk ke ModKitsu lewat launcher, yang sudah masuk ke akun pemain.
3. ModKitsu menandatangani izin berisi ID akun, nickname, server, dan kode acak itu. Izin berlaku sekali dan sangat singkat.
4. Plugin memeriksa tanda tangan. Bila cocok, pemain masuk dengan nickname ModKitsu-nya. Bila tidak, pemain ditolak sebelum masuk ke dunia.

Aturan keamanan:

- Token akun ModKitsu tidak pernah dikirim ke server Minecraft.
- Izin untuk satu server tidak bisa dipakai di server lain, jadi server jahat tidak bisa menyamar sebagai pemain.
- Data pemain terikat pada ID akun, bukan nama, sehingga tidak pindah tangan saat nickname berganti.
- Pemilik server memilih nasib pemain tanpa mod: ditolak, atau diserahkan ke plugin login lain.
- Bila ModKitsu tidak bisa dihubungi, pemain baru ditolak, bukan diloloskan.

Batasnya: ini memeriksa **akun ModKitsu**, bukan lisensi Minecraft, dan tidak memberi akses ke game.

Yang masih harus diputuskan: nickname ModKitsu yang sama dengan nama pemain Minecraft berlisensi lain, cara
memindahkan data pemain lama ke ID akun, dan versi Minecraft yang didukung lebih dulu.

## 15. Risiko

| Risiko | Tindakan |
| --- | --- |
| Mojang menolak atau lama menyetujui aplikasi | Ajukan sekarang; tahap A, B, dan sebagian E tetap berjalan |
| Launcher dikira produk resmi | Tidak memakai logo atau karya Mojang; tulisan "bukan produk resmi" di pemasang dan aplikasi |
| Webview berbeda di tiap OS, terutama Linux | Uji di ketiganya sejak tahap A |
| Pemasang Forge lama beragam | Didukung per kelompok versi, dengan tes untuk tiap kelompok |
| Antivirus salah mendeteksi | Build terbuka dan bertanda tangan |

## Sumber

- [EULA Minecraft](https://www.minecraft.net/eula): unduhan game harus dari sumber yang diizinkan Mojang, dan alat pihak ketiga tidak boleh terlihat resmi
- [Izin API layanan Java Edition](https://help-redesign.zendesk.com/hc/en-us/articles/38994884924941-Java-Edition-Game-Service-API-Review-or-Application-Process)
- [Alur login Microsoft](https://minecraft.wiki/w/Minecraft_Wiki:Projects/wiki.vg_merge/Microsoft_Authentication_Scheme)
- [Formulir izin, menurut dokumentasi mcproto](https://mcproto.readthedocs.io/en/stable/usage/authentication/)
- [Perpindahan Bedrock ke GDK](https://learn.microsoft.com/en-us/minecraft/creator/documents/gdkpcprojectfolder)
- [Daftar versi Mojang](https://piston-meta.mojang.com/mc/game/version_manifest_v2.json) dan daftar Java Mojang, dibaca 2026-12-27
