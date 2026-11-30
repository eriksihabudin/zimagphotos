# ZimaGPhotos

Web UI, Folder Picker, dan Backup Scheduler untuk **ZimaOS** / **CasaOS** / Docker (berbasis [xob0t/gotohp](https://github.com/xob0t/gotohp)).

## Fitur Lengkap

- **Semua fitur `gotohp`**:
  - Unlimited upload (spoof Pixel XL, bisa dimatikan dengan **Use Quota**)
  - Mode **Storage Saver**
  - **Multi-account** Google Photos (Embedded Setup via `oauth_token` cookie atau raw credential string `androidId=...`)
  - **Real-time upload progress** via Server-Sent Events (SSE): total item, bytes, kecepatan (MB/s), waktu berjalan, progress per-thread, warnings, dan cancel upload
  - Konfigurasi lengkap: Upload Threads (1–16), Recursive Scan, Force Upload (lewati cek duplikat), Pair Apple Live Photos (+ Skip Incomplete / Update Existing to Live), Disable Unsupported Files Filter, Set Upload Date from Filename, Delete From Host After Upload, Exclude Pattern (Regex), dan Proxy (HTTP/SOCKS5)
  - Target **Album** manual atau **Auto Album per Folder**
  - **CLI mode** tetap tersedia (`gotohp upload ...`, `gotohp creds ...`)
- **NAS Folder Picker**:
  - Jelajahi folder yang di-mount ke container (`/photos`, `/media`, dll.), filter, tampilkan hidden files, dan pilih beberapa folder/file sekaligus untuk langsung di-upload
  - Mendukung juga **Drag & Drop** langsung dari browser
- **Backup Scheduler (Cron)**:
  - Buat jadwal backup otomatis (preset Every 15m, Hourly, Every 6h, Daily, Weekly, atau Custom Cron)
  - Pilih folder NAS via Folder Picker, pilih akun Google, dan pilih apakah memakai Global Settings atau custom settings per-schedule
  - Tombol **Run Now**, toggle Enable/Disable, preview jadwal berikutnya, dan **Run History** persisten

## Cara Install & Update di ZimaOS

### Opsi 1: Custom App di Dashboard ZimaOS (Direkomendasikan — Mendukung Update)

1. Setiap push ke branch `main` otomatis mem-build multi-arch Docker image (`amd64` & `arm64`) ke GitHub Container Registry: `ghcr.io/eriksihabudin/zimagphotos:latest`.
   - *Catatan*: Jika package GHCR Anda diset **Private**, jalankan `docker login ghcr.io` sekali di terminal ZimaOS (atau ubah visibilitas package GHCR menjadi **Public**).
2. Di Dashboard ZimaOS, pilih **+ Install a customized app** → **Import**, lalu import file `docker-compose.yml` dari repo ini.
3. Sesuaikan mapping folder foto bila perlu (default: `/DATA/Gallery:/photos`, `/DATA/Media:/media`, dan `/DATA/Backup:/backup`) serta `TZ` (default `Asia/Jakarta`).
4. Saat ada pembaruan di GitHub dan image baru selesai di-build, Anda bisa langsung klik **Update** di ZimaOS App Dashboard.

### Opsi 2: Build & Jalankan Manual via Terminal / SSH ZimaOS

1. Salin atau clone folder project ini ke ZimaOS, lalu masuk ke foldernya.
2. Uncomment `build: .` (dan hapus/comment baris `image:`) di `docker-compose.yml`, lalu jalankan:
   ```bash
   docker compose up -d --build
   ```
3. Buka Web UI di browser:
   ```
   http://<IP-ZIMAOS>:8080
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
4. Salin nilai cookie `oauth_token`, tempel di gotohp, lalu klik **Connect account**.
