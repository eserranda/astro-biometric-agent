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
		configPath     = flag.String("config", "config.json", "Path to branch configuration JSON file")
		runOnce        = flag.Bool("once", false, "Run attendance pull once immediately and exit")
		runOnStart     = flag.Bool("run-on-start", false, "Run an immediate attendance pull on daemon startup before waiting for cron schedules")
		targetDate     = flag.String("date", "", "Optional target date in YYYY-MM-DD format (used with --once)")
		testConnection = flag.Bool("test-connection", false, "Test TCP connection and read device info for all configured devices without sending to API")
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

	loc := astrobio.LoadLocation(cfg.TimeZone)
	log.Printf("Starting Astro Biometric Agent | Branch=%s (%s) | TimeZone=%s | Devices=%d",
		cfg.BranchName, cfg.BranchUUID, loc.String(), len(cfg.Devices))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	puller := agent.NewPuller(cfg)

	// Mode 1: Diagnostic connection test only
	if *testConnection {
		puller.TestDevices()
		return
	}

	// Mode 2: One-shot execution (--once)
	if *runOnce {
		log.Printf("Running in one-shot mode (--once) for date=%q", *targetDate)
		if err := puller.PullAttendancesFromDevices(ctx, *targetDate); err != nil {
			log.Fatalf("Attendance pull failed: %v", err)
		}
		log.Println("One-shot attendance pull finished.")
		return
	}

	// Mode 3: Long-running scheduled service (default: 09:00 and 23:55)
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

