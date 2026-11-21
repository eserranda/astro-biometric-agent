package main

import (
	"astro-biometric-agent/agent"
	"astro-biometric-agent/astrobio"
	"astro-biometric-agent/config"
	"astro-biometric-agent/scheduler"
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	var (
		configPath     = flag.String("config", "config.json", "Path ke file konfigurasi JSON cabang")
		runOnce        = flag.Bool("once", false, "Jalankan penarikan data presensi sekali saja lalu berhenti")
		runOnStart     = flag.Bool("run-on-start", false, "Jalankan penarikan presensi langsung saat aplikasi pertama kali menyala sebelum menunggu jadwal cron")
		targetDate     = flag.String("date", "", "Filter tanggal target opsional dalam format YYYY-MM-DD (digunakan bersama --once)")
		testConnection = flag.Bool("test-connection", false, "Uji koneksi TCP dan baca informasi mesin biometrik tanpa mengirim data ke API pusat")
	)
	flag.Parse()

	if *targetDate != "" {
		if _, err := time.Parse("2006-01-02", *targetDate); err != nil {
			log.Fatalf("Invalid --date format %q, expected YYYY-MM-DD: %v", *targetDate, err)
		}
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	puller, err := agent.NewPuller(cfg)
	if err != nil {
		log.Fatalf("Failed to initialize puller & SQLite store: %v", err)
	}
	defer puller.Close()

	// Sinkronisasi awal konfigurasi branch & daftar mesin dari API pusat (otomatis fallback ke cache SQLite jika offline)
	if err := puller.SyncBranchConfig(ctx); err != nil {
		log.Fatalf("Failed to sync initial branch config: %v", err)
	}

	loc := astrobio.LoadLocation(cfg.TimeZone)
	log.Printf("Starting Astro Biometric Agent | Branch=%s (%s) | TimeZone=%s | Devices=%d",
		cfg.BranchName, cfg.BranchUUID, loc.String(), len(cfg.Devices))

	// Mode 1: Uji diagnostik koneksi ke mesin saja (tanpa kirim ke API)
	if *testConnection {
		puller.TestDevices()
		return
	}

	// Mode 2: Eksekusi sekali jalan (--once)
	if *runOnce {
		log.Printf("Running in one-shot mode (--once) for date=%q", *targetDate)
		if err := puller.PullAttendancesFromDevices(ctx, *targetDate); err != nil {
			log.Fatalf("Attendance pull failed: %v", err)
		}
		log.Println("One-shot attendance pull finished.")
		return
	}

	// Mode 3: Berjalan terus sebagai service terjadwal (default: 09:00 dan 23:55)
	if *runOnStart {
		log.Println("Executing initial pull on startup (--run-on-start)...")
		_ = puller.PullAttendancesFromDevices(ctx, "")
	}

	sched, err := scheduler.NewScheduler(loc, cfg.Schedules, func(jobCtx context.Context) {
		if err := puller.PullAttendancesFromDevices(jobCtx, ""); err != nil {
			log.Printf("[Scheduler] Error during scheduled pull: %v", err)
		}
	})
	if err != nil {
		log.Fatalf("Failed to initialize cron scheduler: %v", err)
	}

	sched.Run(ctx)
	log.Println("Astro Biometric Agent stopped cleanly.")
}
