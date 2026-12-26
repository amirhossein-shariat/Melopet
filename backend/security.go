package main

import (
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pocketbase/pocketbase/core"
)

// Abuse limits that do not depend on the client's IP address (behind a hosting proxy every
// request can appear to come from the same one, so an IP based limit could lock everybody out).

const (
	smsPerMobilePerHour = 5
	smsPerHourDefault   = 100 // whole server; protects the SMS credit. MELOPET_SMS_HOURLY_LIMIT
	smsPerDayDefault    = 500 // whole server. MELOPET_SMS_DAILY_LIMIT
	// wrong SMS codes per number and day: 15 tries against 100,000 codes
	otpMaxWrongPerDay = 15
	loginMaxFailures  = 10
	loginWindow       = 15 * time.Minute

	messagesPerHour = 300 // per clinic account
	filesPerHour    = 40
	ordersPerHour   = 30
)

// slidingWindow counts events per key over a time window.
type slidingWindow struct {
	mu     sync.Mutex
	window time.Duration
	events map[string][]time.Time
	swept  time.Time
}

func newSlidingWindow(window time.Duration) *slidingWindow {
	return &slidingWindow{window: window, events: map[string][]time.Time{}}
}

func (w *slidingWindow) recent(key string, now time.Time) []time.Time {
	list := w.events[key]
	i := 0
	for i < len(list) && now.Sub(list[i]) >= w.window {
		i++
	}
	list = list[i:]
	if len(list) == 0 {
		delete(w.events, key)
	} else {
		w.events[key] = list
	}
	return list
}

func (w *slidingWindow) count(key string) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.recent(key, time.Now()))
}

func (w *slidingWindow) add(key string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := time.Now()
	// keys can come from strangers (mobile numbers, login names): drop the finished ones regularly
	if now.Sub(w.swept) >= w.window {
		w.swept = now
		for k := range w.events {
			w.recent(k, now)
		}
	}
	w.events[key] = append(w.recent(key, now), now)
}
func (w *slidingWindow) reset(key string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.events, key)
}

var (
	smsSent       = newSlidingWindow(time.Hour)
	smsToday      = newSlidingWindow(24 * time.Hour)
	otpWrong      = newSlidingWindow(24 * time.Hour)
	loginFailures = newSlidingWindow(loginWindow)
	clinicWrites  = newSlidingWindow(time.Hour)
)

func envLimit(name string, fallback int) int {
	if n, err := strconv.Atoi(os.Getenv(name)); err == nil && n > 0 {
		return n
	}
	return fallback
}

// allowSMS reports whether one more code may be sent to this mobile number right now, and
// counts it when allowed.
func allowSMS(mobile string) bool {
	if smsSent.count(mobile) >= smsPerMobilePerHour || otpWrong.count(mobile) >= otpMaxWrongPerDay ||
		smsSent.count("*") >= envLimit("MELOPET_SMS_HOURLY_LIMIT", smsPerHourDefault) ||
		smsToday.count("*") >= envLimit("MELOPET_SMS_DAILY_LIMIT", smsPerDayDefault) {
		return false
	}
	smsSent.add(mobile)
	smsSent.add("*")
	smsToday.add("*")
	return true
}

// allowMessage and allowOrder stop one clinic account from flooding the lab or filling the disk.
func allowMessage(clinicID string, withFile bool) bool {
	if clinicWrites.count("msg:"+clinicID) >= messagesPerHour || (withFile && clinicWrites.count("file:"+clinicID) >= filesPerHour) {
		return false
	}
	clinicWrites.add("msg:" + clinicID)
	if withFile {
		clinicWrites.add("file:" + clinicID)
	}
	return true
}

func allowOrder(clinicID string) bool {
	if clinicWrites.count("order:"+clinicID) >= ordersPerHour {
		return false
	}
	clinicWrites.add("order:" + clinicID)
	return true
}

// registerSecurity locks an account for a while after repeated wrong passwords (admin and
// dashboard logins; clinics sign in with SMS codes).
func registerSecurity(app core.App) {
	app.OnRecordAuthWithPasswordRequest("users", core.CollectionNameSuperusers).BindFunc(
		func(e *core.RecordAuthWithPasswordRequestEvent) error {
			key := e.Collection.Name + ":" + strings.ToLower(strings.TrimSpace(e.Identity))
			if e.Record != nil {
				key = e.Collection.Name + ":" + e.Record.Id
			}
			if loginFailures.count(key) >= loginMaxFailures {
				return e.TooManyRequestsError("چند بار رمز اشتباه وارد شده است؛ ۱۵ دقیقه دیگر دوباره تلاش کنید", nil)
			}
			if err := e.Next(); err != nil {
				loginFailures.add(key)
				return err
			}
			loginFailures.reset(key)
			return nil
		})
}

// ensureSuperuser creates the database dashboard account (/_/) from env vars on hosts where
// no shell is available. It never changes the password of an account that already exists.
func ensureSuperuser(app core.App) error {
	email := strings.TrimSpace(os.Getenv("MELOPET_SUPERUSER_EMAIL"))
	password := os.Getenv("MELOPET_SUPERUSER_PASSWORD")
	if email == "" || password == "" {
		return nil
	}
	if _, err := app.FindAuthRecordByEmail(core.CollectionNameSuperusers, email); err == nil {
		return nil
	}
	col, err := app.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if err != nil {
		return err
	}
	r := core.NewRecord(col)
	r.SetEmail(email)
	r.SetPassword(password)
	return app.Save(r)
}
