# Rencana Perbaikan & Pengembangan `astro-biometric-agent` (serta Sinkronisasi `astro-server` / `astro-worker`)

Dokumen ini merinci rencana perbaikan menyeluruh untuk mengatasi seluruh celah teknis, risiko kehilangan data presensi di cabang, optimasi protokol TCP biometrik, hingga pembersihan kode lama pada `astro-worker`.

---

## Ringkasan Masalah yang Akan Diselesaikan

1. **Risiko Data Absensi Hilang saat Internet Cabang Putus & Shift Lintas Hari (Lewat 23:55)**
   - Agent hanya menarik 1 tanggal (`hari ini`) dan hanya mencoba kirim ulang (retry) selama ~9 detik. Jika internet cabang mati saat jam `23:55` atau karyawan tap antara `23:55–23:59`, data tidak pernah terkirim keesokan harinya.
2. **Logika Deduplikasi `C/In` (Check-In) Rawan Tertimpa Tap Terakhir**
   - Saat ini baik `C/In` maupun `C/Out` selalu ditimpa oleh tap terakhir di hari yang sama. Jika karyawan sudah tap `C/In` pagi tepat waktu lalu tidak sengaja tap `C/In` lagi di siang/sore hari, jam masuk pagi akan tertimpa dan dihitung terlambat.
3. **Pemanggilan `getUsersBuffer()` yang Tidak Perlu & Belum Ada `DisableDevice`/`EnableDevice`**
   - Setiap kali `GetAttendances()` dipanggil, agent mengunduh seluruh daftar user (`CMD_USERTEMP_RRQ`) dan membuangnya. Selain lambat, mesin juga belum di-*disable* sementara (`CMD_DISABLEDEVICE`) saat buffer dibaca sehingga rawan bentrok jika ada karyawan yang tap bersamaan.
4. **Pembacaan Paket TCP (`receiveData` & `sendCommand`) Belum Tahan Fragmentasi Paket LAN/WiFi**
   - Satu kali `conn.Read()` pada `receiveData()` tidak menjamin seluruh byte paket TCP langsung diterima utuh pada jaringan cabang yang padat/lambat.
5. **Konfigurasi Mesin (`devices`) Statis & Jebakan Default `active: false`**
   - Jika properti `"active": true` lupa ditulis pada `config.json`, Go menganggap `false` dan melewati mesin. Selain itu, daftar mesin cabang sebaiknya dapat disinkronkan otomatis dari database `fingerprint_devices` di `astro-server` (dengan fallback ke `config.json`).
6. **Frekuensi Jadwal Tarik & Pembersihan Cron Lama di `astro-worker`**
   - Menambahkan jadwal tarik yang lebih ideal di cabang serta menonaktifkan/menghapus cron `RegisterPullAttendanceJob` di `astro-worker` pusat agar tidak terus-menerus gagal menghubungi IP lokal cabang.

---

## Tahapan Implementasi

### Tahap 1: Perbaikan Protokol TCP & Optimasi Mesin (`d:\astro-biometric-agent\astrobio`)

**File yang diubah:**
- [`astrobio/attendance.go`](file:///d:/astro-biometric-agent/astrobio/attendance.go)
- [`astrobio/protocol.go`](file:///d:/astro-biometric-agent/astrobio/protocol.go)
- [`astrobio/astrobio.go`](file:///d:/astro-biometric-agent/astrobio/astrobio.go)

**Detail Perubahan:**
1. **Hapus `d.getUsersBuffer()` dari `GetAttendances()`** di [`astrobio/attendance.go`](file:///d:/astro-biometric-agent/astrobio/attendance.go#L16-L18) agar penarikan log presensi langsung membaca ukuran dan buffer `CMD_ATTLOG_RRQ` tanpa mengunduh tabel user terlebih dahulu.
2. **Tambahkan penguncian sementara (`DisableDevice` & `defer EnableDevice`)** saat menarik `GetAttendances()` supaya sensor mesin tidak menerima tap di tengah transfer buffer TCP, serta pastikan `EnableDevice` selalu dipanggil kembali meskipun terjadi error baca.
3. **Perbaiki pembacaan stream TCP (`receiveData` & `sendCommand`)** di [`astrobio/protocol.go`](file:///d:/astro-biometric-agent/astrobio/protocol.go#L394-L408) dan [`astrobio/astrobio.go`](file:///d:/astro-biometric-agent/astrobio/astrobio.go#L207-L217):
   - Pastikan pembacaan header paket TCP minimal membaca 16 byte penuh (`io.ReadFull` atau baca bertahap berdasarkan panjang payload di header TCP `testTCPTop`).
   - Pastikan `receiveData` membaca sesuai kebutuhan chunk tanpa terputus oleh fragmentasi paket TCP.
4. **Cek & Laporkan Selisih Jam Mesin (`GetTime`)**:
   - Saat terkoneksi ke mesin, baca jam internal mesin (`GetTime()`) dan tampilkan peringatan di log apabila jam mesin meleset lebih dari 2 menit dibanding waktu server cabang (serta opsi konfigurasi `"sync_device_time": true` jika ingin otomatis menyamakan jam mesin).

---

### Tahap 2: Perbaikan Deduplikasi `C/In` vs `C/Out` (`d:\astro-biometric-agent\agent\puller.go`)

**File yang diubah:**
- [`agent/puller.go`](file:///d:/astro-biometric-agent/agent/puller.go)

**Detail Perubahan:**
1. Ubah aturan deduplikasi per `uniqueKey` (`FingerID|Date|Condition`):
   - Jika `Condition == "C/In"` (Check-In): simpan tap dengan **`TimeMillis` paling awal (terkecil)** pada tanggal tersebut.
   - Jika `Condition == "C/Out"` (Check-Out): simpan tap dengan **`TimeMillis` paling akhir (terbesar)** pada tanggal tersebut.
2. Dengan membandingkan `TimeMillis` secara eksplisit (`record.TimeMillis < existing.TimeMillis` untuk `C/In` dan `record.TimeMillis > existing.TimeMillis` untuk `C/Out`), hasil deduplikasi tetap akurat walaupun urutan log dari mesin tidak terurut.

---

### Tahap 3: Mekanisme Anti-Hilang Data (*Offline Retry Queue* & *Lookback* H-1)

**File yang diubah / ditambah:**
- [`agent/puller.go`](file:///d:/astro-biometric-agent/agent/puller.go)
- [`agent/queue.go`](file:///d:/astro-biometric-agent/agent/queue.go) *(File baru)*
- [`config/config.go`](file:///d:/astro-biometric-agent/config/config.go)

**Detail Perubahan:**
1. **Lookback Otomatis (`lookback_days`)**:
   - Saat jadwal cron berjalan (tanpa `--date` spesifik), selain memproses tanggal **hari ini (`H`)**, agent juga otomatis memproses **kemarin (`H-1`)** (default `lookback_days: 1`, dapat diatur di `config.json`).
   - Manfaat:
     - Menangkap tap karyawan antara pukul `23:55–23:59` kemarin malam yang terlewat setelah cron `23:55`.
     - Menangkap data kemarin apabila tadi malam mesin/jaringan sempat mati.
     - Aman terhadap duplikasi karena `VerifyAttendanceV3` di server pusat sudah idempoten untuk data yang sudah masuk.
2. **Penyimpanan Antrean Gagal Kirim Lokal (`pending_queue.json`)**:
   - Jika setelah 3x retry HTTP ke `/internal/process-attendance` internet cabang masih putus atau server pusat masih down, batch `AttendanceRecord` beserta `device_uuid` disimpan ke file lokal (`pending_queue.json`).
   - Setiap kali siklus jadwal berikutnya berjalan (atau saat aplikasi menyala), agent akan mengirim ulang isi `pending_queue.json` terlebih dahulu sebelum/sesudah menarik data baru, dan menghapusnya dari file setelah server merespons `HTTP 200 OK`.

---

### Tahap 4: Perbaikan Konfigurasi & Sinkronisasi Daftar Mesin dari Server Pusat

**File yang diubah:**
- [`config/config.go`](file:///d:/astro-biometric-agent/config/config.go)
- [`config.example.json`](file:///d:/astro-biometric-agent/config.example.json)
- [`agent/client.go`](file:///d:/astro-biometric-agent/agent/client.go)
- [`agent/puller.go`](file:///d:/astro-biometric-agent/agent/puller.go)
- *(Opsional di `astro-server`)*:
  - [`d:\astro-server\app\fingerprint-device\fingerprint_device_handler.go`](file:///d:/astro-server/app/fingerprint-device/fingerprint_device_handler.go)
  - [`d:\astro-server\app\fingerprint-device\fingerprint_device_usecase.go`](file:///d:/astro-server/app/fingerprint-device/fingerprint_device_usecase.go)

**Detail Perubahan:**
1. **Default `Active = true` pada `DeviceConfig`**:
   - Ubah `Active *bool` di [`config/config.go`](file:///d:/astro-biometric-agent/config/config.go#L26) sehingga jika field `"active"` tidak ditulis di `config.json`, nilai default-nya adalah `true` (aktif).
2. **Perbarui Jadwal Default (`DefaultSchedules`)**:
   - Tambahkan jadwal siang/sore (misal `09:00`, `14:00`, `18:00`, `23:55`) atau tetap dapat dikustomisasi penuh melalui `config.json`.
3. **Sinkronisasi Daftar Mesin Otomatis dari API Pusat (dengan Fallback `config.json`)**:
   - Tambahkan endpoint internal `GET /internal/fingerprint-devices?branch_uuid=...` di `astro-server` (dilindungi `X-Internal-Key`).
   - Jika di `config.json` opsi `"sync_devices_from_api": true` diaktifkan (atau `devices` dikosongkan), agent akan mengambil daftar mesin aktif (`uuid`, `name`, `ip_address`, `port`, `pin`) untuk `branch_uuid` tersebut langsung dari server pusat, dan menyimpannya sebagai cache lokal jika sewaktu-waktu API tidak terjangkau.

---

### Tahap 5: Pembersihan Cron Penarikan Mesin Finger di `astro-worker` Pusat

**File yang diubah di `d:\astro-server\astro-worker`:**
- [`d:\astro-server\astro-worker\main.go`](file:///d:/astro-server/astro-worker/main.go#L162-L165)
- [`d:\astro-server\astro-worker\cron\attendance_pull.go`](file:///d:/astro-server/astro-worker/cron/attendance_pull.go)
- [`d:\astro-server\astro-worker\attendance\attendance_usecase.go`](file:///d:/astro-server/astro-worker/attendance/attendance_usecase.go#L338-L484)

**Detail Perubahan:**
1. Nonaktifkan/hapus pendaftaran `cron.RegisterPullAttendanceJob` di [`astro-worker/main.go`](file:///d:/astro-server/astro-worker/main.go#L162-L165) agar `astro-worker` di server pusat tidak lagi mencoba melakukan koneksi TCP langsung ke IP LAN mesin finger cabang.
2. Bersihkan method `PullAttendancesFromDevice` dan `sendToAPI` dari `AttendanceUsecase` di `astro-worker` (atau beri tanda *deprecated* sesuai instruksi Anda).

---

## Urutan Eksekusi

- [x] **Tahap 1:** Perbaikan protokol TCP & optimasi `GetAttendances` di package `astrobio`
- [x] **Tahap 2:** Perbaikan deduplikasi `C/In` (paling awal) vs `C/Out` (paling akhir) di `agent/puller.go`
- [x] **Tahap 3:** Penambahan *Lookback* H-1 & *Offline Retry Queue* (`agent/queue.go`)
- [x] **Tahap 4:** Perbaikan `config.go` (`Active` default `true` & `LookbackDays` default `1`, jadwal cron)
- [ ] **Tahap 5:** Menonaktifkan/menghapus cron penarikan mesin finger lama di `astro-worker` *(dilewati sesuai izin direktori)*
- [x] **Tahap 6:** Pengujian kompilasi (`go build` & unit test)

