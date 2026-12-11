  # Astro Biometric Agent (`astro-biometric-agent`)

Aplikasi agen mandiri (*standalone*) untuk menarik data presensi dari mesin biometrik (Fingerprint / Face / RFID) di jaringan lokal cabang (LAN) dan mengirimkannya ke endpoint server utama Astro (`POST /agent/process-attendance`).

## Fitur Utama
- **Pure Go & Tanpa CGO (`CGO_ENABLED=0`):** Menggunakan driver SQLite *pure Go* (`modernc.org/sqlite`), sehingga kode dapat langsung di-*clone* dan di-*build* di server Ubuntu cabang (maupun di Windows sebagai cadangan) tanpa memerlukan `gcc` atau paket C tambahan.
- **Log Status Sinkronisasi SQLite (`sync_logs` di `astro_agent.db`):**
  - Tidak menduplikasi data presensi karyawan ke database lokal, melainkan hanya mencatat status sinkronisasi per mesin dan tanggal (`SUCCESS`, `FAILED`, atau `EMPTY`).
  - **Tahan Mati Lampu & Gangguan Internet:** Jika terjadi mati listrik atau internet cabang putus saat jadwal berjalan, pada jadwal berikutnya agent otomatis membaca tabel `sync_logs` untuk mencari tanggal mana saja yang berstatus `FAILED` atau terlewat, lalu menarik ulang data tanggal tersebut langsung dari mesin finger dan mengirimkannya ke API Astro.
- **Deduplikasi Presensi Akurat:**
  - **`C/In` (Check-In):** Mengambil waktu tap **paling awal** pada tanggal tersebut agar jam masuk pagi tidak tertimpa jika karyawan tidak sengaja tap ulang.
  - **`C/Out` (Check-Out):** Mengambil waktu tap **paling akhir** pada tanggal tersebut.
- **Package `astrobio` Stabil & Aman:**
  - Mengunci sementara sensor mesin (`CMD_DISABLEDEVICE` / `CMD_ENABLEDEVICE`) selama pembacaan buffer TCP agar data tidak korup saat ada karyawan yang tap bersamaan.
  - Mendeteksi dan memberi peringatan di log jika jam internal mesin meleset (*clock drift* > 2 menit) dari waktu server cabang.
- **Penjadwalan Otomatis & Lookback H-1:** Default berjalan setiap pukul **09:00**, **14:00**, **18:00**, dan **23:55** mengikuti zona waktu (`timezone`) cabang, disertai pemeriksaan `lookback_days` (default `1` hari ke belakang) untuk memastikan absensi malam sebelum pergantian hari tidak terlewat.

---

## Konfigurasi (`config.json`)

Salin [`config.example.json`](file:///d:/astro-biometric-agent/config.example.json) menjadi `config.json` dan sesuaikan dengan identitas cabang:

```json
{
  "astro_api_url": "https://api.domain-astro-anda.com",
  "internal_api_key": "isi-dengan-INTERNAL_API_KEY-server-utama",
  "company_uuid": "00000000-0000-0000-0000-000000000000",
  "branch_uuid": "00000000-0000-0000-0000-000000000000",
  "branch_name": "Cabang 1",
  "timezone": "Asia/Makassar",
  "lookback_days": 1,
  "db_path": "astro_agent.db",
  "schedules": [
    "0 9 * * *",
    "0 14 * * *",
    "0 18 * * *",
    "55 23 * * *"
  ],
  "devices": [
    {
      "uuid": "00000000-0000-0000-0000-000000000000",
      "name": "Mesin Biometric Lobby Cabang 1",
      "ip_address": "192.168.1.201",
      "port": 4370,
      "pin": 0,
      "active": true
    }
  ]
}
```

> **Catatan:** Properti `"active"` pada `devices` bersifat opsional dan otomatis bernilai `true` jika tidak ditulis. Properti `"db_path"` juga opsional (default: `"astro_agent.db"`).

---

## Cara Clone & Build Langsung di Server Ubuntu Cabang (Utama)

1. Clone repositori dan build binary langsung di server Ubuntu cabang:
   ```bash
   sudo git clone https://github.com/eserranda/astro-biometric-agent.git /opt/astro-biometric-agent
   cd /opt/astro-biometric-agent
   sudo go build -ldflags="-s -w" -o astro-biometric-agent .
   sudo chmod +x /opt/astro-biometric-agent/astro-biometric-agent
   ```

2. Buat file konfigurasi `config.json`:
   ```bash
   sudo cp config.example.json config.json
   sudo nano config.json
   ```

---

## Cara Build dari Windows (Backup Cross-Compile ke `linux/amd64`)

Jika ingin mem-build binary Linux dari komputer Windows sebagai cadangan:

```powershell
cd d:\astro-biometric-agent
$env:CGO_ENABLED="0"; $env:GOOS="linux"; $env:GOARCH="amd64"; go build -ldflags="-s -w" -o astro-biometric-agent .
```

---

## Pengujian & Menjalankan Service di Ubuntu Cabang

1. **Tes Koneksi ke Mesin Biometrik Lokal (Tanpa Kirim ke API):**
   ```bash
   /opt/astro-biometric-agent/astro-biometric-agent -config /opt/astro-biometric-agent/config.json --test-connection
   ```

2. **Tes Tarik & Kirim Sekali Jalan (`--once`):**
   ```bash
   # Tarik absensi hari ini (beserta tanggal yang berstatus FAILED / belum lengkap di sync_logs)
   /opt/astro-biometric-agent/astro-biometric-agent -config /opt/astro-biometric-agent/config.json --once

   # Tarik paksa absensi untuk tanggal tertentu (format YYYY-MM-DD)
   /opt/astro-biometric-agent/astro-biometric-agent -config /opt/astro-biometric-agent/config.json --once --date 2026-11-05
   ```

3. **Pasang Sebagai Service Systemd Ubuntu (Berjalan Otomatis Sesuai Jadwal):**
   ```bash
   sudo cp /opt/astro-biometric-agent/deploy/astro-biometric-agent.service /etc/systemd/system/
   sudo systemctl daemon-reload
   sudo systemctl enable --now astro-biometric-agent
   sudo systemctl status astro-biometric-agent
   ```

4. **Melihat Log Service di Ubuntu:**
   ```bash
   sudo journalctl -u astro-biometric-agent -f
   ```
