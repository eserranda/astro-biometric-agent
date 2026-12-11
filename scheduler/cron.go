package scheduler

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"
)

// CronSpec merepresentasikan ekspresi cron standar 5 kolom yang telah di-parse (menit, jam, tanggal, bulan, hari-dalam-minggu).
type CronSpec struct {
	Raw         string
	minutes     map[int]bool
	hours       map[int]bool
	daysOfMonth map[int]bool
	months      map[int]bool
	daysOfWeek  map[int]bool
}

// ParseCron mem-parsing string cron 5 kolom standar, contohnya "0 9 * * *" atau "55 23 * * *".
func ParseCron(expr string) (*CronSpec, error) {
	fields := strings.Fields(strings.TrimSpace(expr))
	if len(fields) != 5 {
		return nil, fmt.Errorf("invalid cron expression %q: expected 5 fields (minute hour dom month dow)", expr)
	}

	minutes, err := parseField(fields[0], 0, 59)
	if err != nil {
		return nil, fmt.Errorf("invalid minute field %q in %q: %w", fields[0], expr, err)
	}
	hours, err := parseField(fields[1], 0, 23)
	if err != nil {
		return nil, fmt.Errorf("invalid hour field %q in %q: %w", fields[1], expr, err)
	}
	dom, err := parseField(fields[2], 1, 31)
	if err != nil {
		return nil, fmt.Errorf("invalid day-of-month field %q in %q: %w", fields[2], expr, err)
	}
	months, err := parseField(fields[3], 1, 12)
	if err != nil {
		return nil, fmt.Errorf("invalid month field %q in %q: %w", fields[3], expr, err)
	}
	dow, err := parseField(fields[4], 0, 6)
	if err != nil {
		return nil, fmt.Errorf("invalid day-of-week field %q in %q: %w", fields[4], expr, err)
	}

	return &CronSpec{
		Raw:         expr,
		minutes:     minutes,
		hours:       hours,
		daysOfMonth: dom,
		months:      months,
		daysOfWeek:  dow,
	}, nil
}

// Matches memeriksa apakah waktu yang diberikan cocok dengan jadwal cron ini.
func (c *CronSpec) Matches(t time.Time) bool {
	return c.minutes[t.Minute()] &&
		c.hours[t.Hour()] &&
		c.daysOfMonth[t.Day()] &&
		c.months[int(t.Month())] &&
		c.daysOfWeek[int(t.Weekday())]
}

func parseField(field string, minVal, maxVal int) (map[int]bool, error) {
	result := make(map[int]bool)
	parts := strings.Split(field, ",")

	for _, part := range parts {
		step := 1
		rangePart := part

		if strings.Contains(part, "/") {
			sub := strings.SplitN(part, "/", 2)
			rangePart = sub[0]
			s, err := strconv.Atoi(sub[1])
			if err != nil || s <= 0 {
				return nil, fmt.Errorf("invalid step value %q", part)
			}
			step = s
		}

		var start, end int
		if rangePart == "*" {
			start = minVal
			end = maxVal
		} else if strings.Contains(rangePart, "-") {
			bounds := strings.SplitN(rangePart, "-", 2)
			s, err1 := strconv.Atoi(bounds[0])
			e, err2 := strconv.Atoi(bounds[1])
			if err1 != nil || err2 != nil || s < minVal || e > maxVal || s > e {
				return nil, fmt.Errorf("invalid range %q", rangePart)
			}
			start = s
			end = e
		} else {
			val, err := strconv.Atoi(rangePart)
			if err != nil || val < minVal || val > maxVal {
				return nil, fmt.Errorf("value %q out of bounds [%d..%d]", rangePart, minVal, maxVal)
			}
			start = val
			end = val
		}

		for v := start; v <= end; v += step {
			result[v] = true
		}
	}

	return result, nil
}

// Scheduler menjalankan daftar ekspresi cron sesuai dengan zona waktu (Location) cabang.
type Scheduler struct {
	loc   *time.Location
	specs []*CronSpec
	task  func(ctx context.Context)
}

// NewScheduler membuat instance Scheduler baru
// untuk zona waktu dan daftar ekspresi cron yang diberikan.
func NewScheduler(loc *time.Location, expressions []string, task func(ctx context.Context)) (*Scheduler, error) {
	if loc == nil {
		loc = time.Local
	}

	specs := make([]*CronSpec, 0, len(expressions))
	for _, expr := range expressions {
		spec, err := ParseCron(expr)
		if err != nil {
			return nil, err
		}
		specs = append(specs, spec)
	}

	return &Scheduler{
		loc:   loc,
		specs: specs,
		task:  task,
	}, nil
}

// Run berjalan terus-menerus dan mengeksekusi task setiap kali
// jadwal cron terpenuhi hingga context dibatalkan.
func (s *Scheduler) Run(ctx context.Context) {
	for _, spec := range s.specs {
		log.Printf("[Scheduler] Registered schedule: %q (Timezone: %s)", spec.Raw, s.loc.String())
	}

	lastTriggeredMinute := ""

	for {
		now := time.Now().In(s.loc)
		// Tunggu hingga awal menit berikutnya
		nextMinute := now.Truncate(time.Minute).Add(time.Minute)
		waitDuration := time.Until(nextMinute)
		if waitDuration <= 0 {
			waitDuration = time.Second
		}

		timer := time.NewTimer(waitDuration)
		select {
		case <-ctx.Done():
			timer.Stop()
			log.Println("[Scheduler] Stopping scheduler gracefully...")
			return
		case <-timer.C:
			current := time.Now().In(s.loc)
			minuteKey := current.Format("2006-01-02 15:04")
			if minuteKey == lastTriggeredMinute {
				continue
			}

			for _, spec := range s.specs {
				if spec.Matches(current) {
					lastTriggeredMinute = minuteKey
					log.Printf("[Scheduler] Triggered schedule %q at %s", spec.Raw, current.Format("2006-01-02 15:04:05 MST"))
					s.task(ctx)
					break
				}
			}
		}
	}
}
