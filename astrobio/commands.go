package astrobio

const (
	USHRT_MAX = 65535
	MAX_CHUNK = 0xFFC0

	// Perintah Database & Record Mesin
	CMD_DB_RRQ          = 7  // Membaca data dari mesin
	CMD_USER_WRQ        = 8  // Mengunggah informasi user (dari PC ke mesin)
	CMD_USERTEMP_RRQ    = 9  // Membaca template sidik jari atau data user secara keseluruhan
	CMD_USERTEMP_WRQ    = 10 // Mengunggah template sidik jari
	CMD_OPTIONS_RRQ     = 11 // Membaca parameter konfigurasi mesin (contoh: SerialNumber)
	CMD_OPTIONS_WRQ     = 12 // Mengatur parameter konfigurasi mesin
	CMD_ATTLOG_RRQ      = 13 // Membaca seluruh log presensi
	CMD_CLEAR_DATA      = 14 // Menghapus data pada mesin
	CMD_CLEAR_ATTLOG    = 15 // Menghapus seluruh log presensi pada mesin
	CMD_DELETE_USER     = 18 // Menghapus user tertentu dari mesin
	CMD_DELETE_USERTEMP = 19 // Menghapus template sidik jari tertentu dari mesin
	CMD_CLEAR_ADMIN     = 20 // Menghapus hak akses admin pada mesin
	CMD_USERGRP_RRQ     = 21 // Membaca grup user
	CMD_USERGRP_WRQ     = 22 // Mengatur grup user
	CMD_USERTZ_RRQ      = 23 // Membaca pengaturan zona waktu user
	CMD_USERTZ_WRQ      = 24 // Menulis pengaturan zona waktu user
	CMD_GRPTZ_RRQ       = 25 // Membaca pengaturan zona waktu grup
	CMD_GRPTZ_WRQ       = 26 // Menulis pengaturan zona waktu grup
	CMD_TZ_RRQ          = 27 // Membaca pengaturan zona waktu mesin
	CMD_TZ_WRQ          = 28 // Menulis pengaturan zona waktu mesin
	CMD_ULG_RRQ         = 29 // Membaca kombinasi pembuka kunci pintu
	CMD_ULG_WRQ         = 30 // Menulis kombinasi pembuka kunci pintu
	CMD_UNLOCK          = 31 // Membuka kunci pintu (unlock)
	CMD_CLEAR_ACC       = 32 // Mengembalikan pengaturan Access Control ke kondisi awal
	CMD_CLEAR_OPLOG     = 33 // Menghapus seluruh log operasi mesin
	CMD_OPLOG_RRQ       = 34 // Membaca log operasi mesin
	CMD_GET_FREE_SIZES  = 50 // Membaca status kapasitas mesin (jumlah user, jumlah log presensi, dll)
	CMD_ENABLE_CLOCK    = 57 // Memastikan jam layar mesin berada pada kondisi normal
	CMD_STARTVERIFY     = 60 // Memulai mode autentikasi/verifikasi pada mesin
	CMD_STARTENROLL     = 61 // Memulai mode pendaftaran (enroll) user pada mesin
	CMD_CANCELCAPTURE   = 62 // Membatalkan mode pembacaan/pendaftaran sidik jari
	CMD_STATE_RRQ       = 64 // Membaca status kondisi mesin
	CMD_WRITE_LCD       = 66 // Menampilkan teks ke layar LCD mesin
	CMD_CLEAR_LCD       = 67 // Membersihkan teks pada layar LCD mesin
	CMD_GET_PINWIDTH    = 69 // Membaca panjang digit ID/PIN user
	CMD_SMS_WRQ         = 70 // Mengunggah pesan singkat (SMS) ke mesin
	CMD_SMS_RRQ         = 71 // Mengunduh pesan singkat (SMS) dari mesin
	CMD_DELETE_SMS      = 72 // Menghapus pesan singkat (SMS) pada mesin
	CMD_UDATA_WRQ       = 73 // Mengatur pesan singkat khusus user
	CMD_DELETE_UDATA    = 74 // Menghapus pesan singkat khusus user
	CMD_DOORSTATE_RRQ   = 75 // Membaca status pintu
	CMD_WRITE_MIFARE    = 76 // Menulis data ke kartu Mifare
	CMD_EMPTY_MIFARE    = 78 // Mengosongkan kartu Mifare

	// Perintah Waktu & Event
	CMD_GET_TIME  = 201 // Membaca waktu internal mesin
	CMD_SET_TIME  = 202 // Mengatur waktu internal mesin
	CMD_REG_EVENT = 500 // Mendaftarkan pembacaan event secara real-time

	// Perintah Kontrol Mesin & Sesi Koneksi
	CMD_CONNECT        = 1000 // Permintaan pembukaan koneksi
	CMD_EXIT           = 1001 // Permintaan pemutusan koneksi
	CMD_ENABLEDEVICE   = 1002 // Mengaktifkan kembali mesin ke kondisi kerja normal
	CMD_DISABLEDEVICE  = 1003 // Menonaktifkan sementara sensor/keypad mesin (menampilkan 'Working...' di LCD)
	CMD_RESTART        = 1004 // Me-restart mesin
	CMD_POWEROFF       = 1005 // Mematikan daya mesin
	CMD_SLEEP          = 1006 // Mengubah mesin ke mode hemat daya (idle/sleep)
	CMD_RESUME         = 1007 // Membangunkan mesin dari mode sleep
	CMD_CAPTUREFINGER  = 1009 // Mengambil gambar sidik jari
	CMD_TEST_TEMP      = 1011 // Menguji apakah template sidik jari sudah ada
	CMD_CAPTUREIMAGE   = 1012 // Mengambil seluruh gambar sensor
	CMD_REFRESHDATA    = 1013 // Menyegarkan (refresh) data internal mesin setelah perubahan
	CMD_REFRESHOPTION  = 1014 // Menyegarkan parameter konfigurasi mesin
	CMD_TESTVOICE      = 1017 // Memutar suara (voice prompt) pada mesin
	CMD_GET_VERSION    = 1100 // Membaca versi firmware mesin
	CMD_CHANGE_SPEED   = 1101 // Mengubah kecepatan transmisi data
	CMD_AUTH           = 1102 // Otentikasi sesi menggunakan PIN/CommKey
	CMD_PREPARE_DATA   = 1500 // Persiapan pengiriman paket data berukuran besar
	CMD_DATA           = 1501 // Pengiriman paket data
	CMD_FREE_DATA      = 1502 // Membersihkan buffer memori yang sudah dibuka pada mesin
	CMD_PREPARE_BUFFER = 1503 // Menyiapkan pembacaan data menggunakan sistem buffer
	CMD_READ_BUFFER    = 1504 // Membaca potongan (chunk) data dari buffer mesin

	// Kode Respons (Acknowledgement) dari Mesin
	CMD_ACK_OK     = 2000 // Perintah berhasil dijalankan
	CMD_ACK_ERROR  = 2001 // Perintah gagal dijalankan
	CMD_ACK_DATA   = 2002 // Mengembalikan data
	CMD_ACK_RETRY  = 2003 // Event terdaftar terjadi / minta pengulangan
	CMD_ACK_REPEAT = 2004 // Tidak tersedia / duplikat
	CMD_ACK_UNAUTH = 2005 // Koneksi belum terotentikasi (membutuhkan PIN/CommKey)

	CMD_ACK_UNKNOWN    = 0xFFFF // Perintah tidak dikenali
	CMD_ACK_ERROR_CMD  = 0xFFFD // Format perintah salah
	CMD_ACK_ERROR_INIT = 0xFFFC // Mesin belum diinisialisasi
	CMD_ACK_ERROR_DATA = 0xFFFB // Data tidak tersedia / tidak valid

	// Flag Event Real-time
	EF_ATTLOG       = 1        // Event verifikasi presensi berhasil secara real-time
	EF_FINGER       = (1 << 1) // Event penekanan jari pada sensor secara real-time
	EF_ENROLLUSER   = (1 << 2) // Event pendaftaran user baru secara real-time
	EF_ENROLLFINGER = (1 << 3) // Event pendaftaran sidik jari secara real-time
	EF_BUTTON       = (1 << 4) // Event penekanan tombol secara real-time
	EF_UNLOCK       = (1 << 5) // Event pintu terbuka secara real-time
	EF_VERIFY       = (1 << 7) // Event proses verifikasi sidik jari secara real-time
	EF_FPFTR        = (1 << 8) // Event pengambilan minutia sidik jari secara real-time
	EF_ALARM        = (1 << 9) // Sinyal alarm

	// Level Hak Akses User pada Mesin
	USER_DEFAULT  = 0
	USER_ENROLLER = 2
	USER_MANAGER  = 6
	USER_ADMIN    = 14

	// Kode Fungsi Data (Function Code)
	FCT_ATTLOG    = 1
	FCT_FINGERTMP = 2
	FCT_OPLOG     = 4
	FCT_USER      = 5
	FCT_SMS       = 6
	FCT_UDATA     = 7
	FCT_WORKCODE  = 8

	// Byte Penanda Header Paket TCP (Magic Bytes)
	MACHINE_PREPARE_DATA_1 = 20560 // 0x5050
	MACHINE_PREPARE_DATA_2 = 32130 // 0x7282
)
