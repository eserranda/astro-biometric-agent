# Astro Biometric Agent (`astro-biometric-agent`)

Aplikasi agen mandiri (*standalone*) untuk menarik data presensi dari mesin biometrik (Fingerprint / Face / RFID) di jaringan lokal cabang (LAN) dan mengirimkannya ke endpoint server utama Astro (`POST /internal/process-attendance`).

## Fitur Utama
- **Standalone & Zero External Dependencies:** Dibangun menggunakan *pure Go standard library*, menghasilkan 1 file binary Linux tanpa dependency tambahan.
- **Package `astrobio` Modular:** Mendukung koneksi TCP ke mesin biometrik dengan penanganan error yang aman (bebas `panic` saat jaringan LAN putus) serta siap dikembangkan untuk manajemen user/hapus log di masa depan.
- **Hemat Request ke Server Utama:** Hanya melakukan HTTP request ke `/internal/process-attendance` apabila terdapat data absensi valid pada hari tersebut.
- **Penjadwalan Otomatis (2x Sehari):** Default berjalan setiap pukul **09:00** (pagi) dan **23:55** (malam) mengikuti zona waktu (`timezone`) masing-masing cabang.

---

## Cara Build untuk Server Ubuntu (`linux/amd64`)

Jalankan perintah berikut dari PowerShell di komputer Windows:

```powershell
cd d:\astro-server\astro-biometric-agent
$env:GOOS="linux"; $env:GOARCH="amd64"; go build -ldflags="-s -w" -o astro-biometric-agent .
```

File binary `astro-biometric-agent` siap di-upload ke kedua server Ubuntu cabang.

---

## Cara Instalasi di Server Ubuntu Cabang

1. Buat direktori di server Ubuntu:
   ```bash
   sudo mkdir -p /opt/astro-biometric-agent
   ```

2. Salin binary `astro-biometric-agent` dan buat `config.json` (dari `config.example.json`) ke `/opt/astro-biometric-agent/`:
   ```bash
   sudo chmod +x /opt/astro-biometric-agent/astro-biometric-agent
   ```

3. **Tes Koneksi ke Mesin Biometrik Lokal (Tanpa Kirim ke API):**
   ```bash
   /opt/astro-biometric-agent/astro-biometric-agent -config /opt/astro-biometric-agent/config.json --test-connection
   ```

4. **Tes Tarik & Kirim Sekali Jalan (`--once`):**
   ```bash
   # Tarik absensi hari ini
   /opt/astro-biometric-agent/astro-biometric-agent -config /opt/astro-biometric-agent/config.json --once

   # Tarik absensi untuk tanggal tertentu (misal jika kemarin internet mati)
   /opt/astro-biometric-agent/astro-biometric-agent -config /opt/astro-biometric-agent/config.json --once --date 2026-11-05
   ```

5. **Pasang Sebagai Service Systemd Ubuntu (Berjalan Otomatis 09:00 & 23:55):**
   ```bash
   sudo cp deploy/astro-biometric-agent.service /etc/systemd/system/
   sudo systemctl daemon-reload
   sudo systemctl enable --now astro-biometric-agent
   sudo systemctl status astro-biometric-agent
   ```

6. **Melihat Log Service di Ubuntu:**
   ```bash
   sudo journalctl -u astro-biometric-agent -f
   ```

