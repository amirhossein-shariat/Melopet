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
	smsPerHourDefault   = 200 // whole server; protects the SMS credit. MELOPET_SMS_HOURLY_LIMIT
	loginMaxFailures    = 10
	loginWindow         = 15 * time.Minute
)

// slidingWindow counts events per key over a time window.
type slidingWindow struct {
	mu     sync.Mutex
	window time.Duration
	events map[string][]time.Time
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
	w.events[key] = append(w.recent(key, now), now)
}

func (w *slidingWindow) reset(key string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.events, key)
}

var (
	smsSent       = newSlidingWindow(time.Hour)
	loginFailures = newSlidingWindow(loginWindow)
)

func smsHourlyLimit() int {
	if n, err := strconv.Atoi(os.Getenv("MELOPET_SMS_HOURLY_LIMIT")); err == nil && n > 0 {
		return n
	}
	return smsPerHourDefault
}

// allowSMS reports whether one more code may be sent to this mobile number right now, and
// counts it when allowed.
func allowSMS(mobile string) bool {
	if smsSent.count(mobile) >= smsPerMobilePerHour || smsSent.count("*") >= smsHourlyLimit() {
		return false
	}
	smsSent.add(mobile)
	smsSent.add("*")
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
