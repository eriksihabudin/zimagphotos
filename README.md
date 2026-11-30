# ZimaGPhotos

Web UI, NAS Folder Picker, Media Preview, dan Backup Scheduler untuk **ZimaOS** / **CasaOS** / Docker — berbasis [xob0t/gotohp](https://github.com/xob0t/gotohp).

## Fitur Lengkap

- **Semua fitur inti `gotohp`**:
  - Unlimited upload (spoof Pixel XL, bisa dimatikan dengan **Use Quota**)
  - Mode **Storage Saver**
  - **Multi-account** Google Photos (Embedded Setup via `oauth_token` cookie atau raw credential string `androidId=...`)
  - **Real-time upload progress** via Server-Sent Events (SSE): total item, bytes, kecepatan (`MB/s`), waktu berjalan, progress per-thread dengan nama file & thumbnail preview, warnings, dan cancel upload
  - Deteksi duplikat otomatis via hash **SHA-1** (file yang sudah ada di Google Photos otomatis di-skip, kecuali **Force Upload** diaktifkan)
  - Konfigurasi lengkap: Upload Threads (1–16), Recursive Scan, Force Upload, Pair Apple Live Photos (+ Skip Incomplete / Update Existing to Live), Disable Unsupported Files Filter, Set Upload Date from Filename, Delete From Host After Upload, Exclude Pattern (Regex), dan Proxy (`HTTP`/`SOCKS5`)
  - Target **Album** manual atau **Auto Album per Folder**
  - **CLI mode** tetap tersedia (`gotohp upload ...`, `gotohp creds ...`)
- **NAS Folder Picker & Media Preview**:
  - Jelajahi folder yang di-mount ke container (`/photos`, `/media`, `/backup`), filter pencarian, tampilkan hidden files, dan pilih beberapa folder/file sekaligus
  - **Thumbnail & Lightbox Preview** untuk foto dan video langsung di Folder Picker dan di kartu progress upload
  - Mendukung **Drag & Drop** langsung dari browser
- **Backup Scheduler (Cron)**:
  - Buat jadwal backup otomatis (preset Every 15m, Hourly, Every 6h, Daily, Weekly, atau Custom Cron)
  - Pilih folder NAS via Folder Picker (mis. `/backup/<nama-smartphone>` di `/DATA/Backup`), pilih akun Google, dan pilih Global Settings atau custom settings per-schedule
  - Tombol **Run Now**, toggle Enable/Disable, preview jadwal berikutnya, dan **Run History** persisten

## Cara Install di ZimaOS

### Opsi 1: Custom App di Dashboard ZimaOS (Direkomendasikan)

1. Pastikan package image `ghcr.io/eriksihabudin/zimagphotos` bersifat **Public** (atau jalankan `docker login ghcr.io` di ZimaOS jika private).
2. Di Dashboard ZimaOS, pilih **+ Install a customized app** → **Import**, lalu pilih atau paste isi file [`docker-compose.yml`](docker-compose.yml).
3. Sesuaikan mapping folder bila perlu:
   - `/DATA/AppData/zimagphotos/config:/config` — konfigurasi, kredensial, jadwal, dan riwayat
   - `/DATA/Gallery:/photos` — folder foto utama
   - `/DATA/Media:/media` — folder media tambahan
   - `/DATA/Backup:/backup` — folder backup smartphone (sub-folder per perangkat)
   - `TZ=Asia/Jakarta` — sesuaikan timezone untuk jadwal cron
4. Buka Web UI di browser:
   ```text
   http://<IP-ZIMAOS>:8080
   ```
5. Untuk update ke versi terbaru di kemudian hari, cukup klik **Update** di ZimaOS Dashboard.

### Opsi 2: Agar Muncul di App Store ZimaOS

Untuk muncul langsung di katalog **App Store ZimaOS** (bukan *Custom App*), ZimaOS membaca daftar aplikasi dari **App Store Repository** berformat CasaOS/ZimaOS (struktur `Apps/ZimaGPhotos/docker-compose.yml` + `icon.png`):

1. **3rd-Party App Store (Paling Cepat)**:
   - Buat repository GitHub publik khusus App Store (atau gunakan repo App Store yang sudah ada) dengan struktur folder `Apps/ZimaGPhotos/docker-compose.yml` (isi dari [`docker-compose.yml`](docker-compose.yml) repo ini).
   - Di ZimaOS, buka **App Store** → klik ikon **+** / **Add App Store** → masukkan URL ZIP / repo App Store tersebut.
2. **Official ZimaOS / CasaOS App Store**:
   - Ajukan Pull Request ke repository resmi [`IceWhaleTech/CasaOS-AppStore`](https://github.com/IceWhaleTech/CasaOS-AppStore) (atau repo App Store ZimaOS terkait) dengan menyertakan `docker-compose.yml` dan ikon aplikasi.

### Opsi 3: Build Manual via Terminal / SSH ZimaOS

```bash
git clone https://github.com/eriksihabudin/zimagphotos.git
cd zimagphotos
# Uncomment `build: .` dan comment `image:` di docker-compose.yml
docker compose up -d --build
```

## Environment Variables

| Variable | Default | Keterangan |
|---|---|---|
| `GOTOHP_PORT` | `8080` | Port Web UI |
| `GOTOHP_HOST` | `0.0.0.0` | Bind address |
| `GOTOHP_CONFIG` | `/config/gotohp.config` | Lokasi file konfigurasi & kredensial |
| `GOTOHP_DATA_DIR` | `/config` | Lokasi `schedules.json`, `history.json`, dan temp upload |
| `GOTOHP_BROWSE_ROOTS` | `/photos,/media,/backup` | Daftar root folder (dipisah koma) yang tampil di Folder Picker |
| `TZ` | `UTC` | Timezone untuk jadwal cron backup (mis. `Asia/Jakarta`) |
| `PUID` / `PGID` | _(opsional)_ | UID/GID pemilik file di ZimaOS |

## Login Akun Google

1. Klik **Add Account** di pojok kanan atas Web UI.
2. Klik **Open sign-in**, login ke akun Google Anda, lalu klik **I agree** (halaman mungkin terus loading/spinner — itu normal).
3. Buka DevTools browser (`F12`) → **Application** (Chrome/Edge) atau **Storage** (Firefox) → **Cookies** → `accounts.google.com`.
4. Salin nilai cookie `oauth_token`, tempel di ZimaGPhotos, lalu klik **Connect account**.

## Keamanan

Web UI ZimaGPhotos dirancang untuk digunakan di jaringan lokal (LAN) atau VPN pribadi (seperti Tailscale) dan belum memiliki login/password aplikasi internal. Jangan mengekspos port `8080` langsung ke internet publik tanpa reverse proxy yang dilengkapi autentikasi.

## Kredit & Lisensi

- Berbasis project asli **[xob0t/gotohp](https://github.com/xob0t/gotohp)**
- Dilisensikan di bawah **MIT License** — lihat [LICENSE](LICENSE).
