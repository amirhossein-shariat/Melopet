package main

import (
	"crypto/subtle"
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/security"
)

// Clinics sign in with mobile number + password. An SMS code is used only twice:
//
//	sign-up:          request-code {mobile, purpose:"signup"} → verify → {proof}
//	                  → POST /api/collections/users/records (with otp_proof and a password)
//	forgot password:  request-code {mobile, purpose:"reset"}  → verify → {proof}
//	                  → reset-password {mobile, proof, password, passwordConfirm}
//
// The code is sent through the SMS panel configured in sms.go; without one these two steps are
// unavailable. Lab admins never use SMS codes (admin ID + password).

var mobileRe = regexp.MustCompile(`^09\d{9}$`)

const (
	otpTTL         = 5 * time.Minute
	otpResendAfter = 20 * time.Second
	otpMaxAttempts = 5
	proofTTL       = 30 * time.Minute

	minPasswordLen = 8
	codeLength     = 5

	purposeSignup = "signup"
	purposeReset  = "reset"
)

type otpEntry struct {
	code     string
	purpose  string
	expires  time.Time
	sentAt   time.Time
	attempts int
}

var (
	otpMu    sync.Mutex
	otpStore = map[string]*otpEntry{}
	proofKey = security.RandomString(48) // per-process; proofs are short-lived anyway
)

type smsError string

func (e smsError) Error() string { return string(e) }

const errSMSNotConfigured = smsError("sms provider is not configured")

func normalizeMobile(s string) string {
	r := strings.NewReplacer("۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4", "۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9")
	return strings.TrimSpace(r.Replace(s))
}

// verifyProof checks a signup proof for the given mobile number.
func verifyProof(token, mobile string) bool {
	if token == "" {
		return false
	}
	claims, err := security.ParseJWT(token, proofKey)
	if err != nil {
		return false
	}
	return claims["typ"] == purposeSignup && claims["mobile"] == mobile
}

// clinicByMobile returns the clinic account of a mobile number (nil when there is none).
func clinicByMobile(app core.App, mobile string) (*core.Record, error) {
	r, err := app.FindFirstRecordByFilter("users", "mobile = {:m}", dbx.Params{"m": mobile})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return r, err
}

func registerAuthRoutes(se *core.ServeEvent) {
	if !loadSMSConfig().configured() {
		se.App.Logger().Warn("No SMS panel configured (MELOPET_SMS_PROVIDER): sign-up and forgot-password are unavailable")
	} else if err := loadSMSConfig().check(); err != nil {
		se.App.Logger().Error("SMS panel is misconfigured: sign-up and forgot-password will fail", "error", err.Error())
	}
	g := se.Router.Group("/api/melopet/auth")

	g.POST("/request-code", func(e *core.RequestEvent) error {
		var body struct {
			Mobile  string `json:"mobile"`
			Purpose string `json:"purpose"`
		}
		if err := e.BindBody(&body); err != nil {
			return e.BadRequestError("درخواست نامعتبر است", err)
		}
		mobile := normalizeMobile(body.Mobile)
		if !mobileRe.MatchString(mobile) {
			return e.BadRequestError("شماره موبایل معتبر نیست", nil)
		}
		if body.Purpose != purposeSignup && body.Purpose != purposeReset {
			return e.BadRequestError("درخواست نامعتبر است", nil)
		}
		user, err := clinicByMobile(e.App, mobile)
		if err != nil {
			return e.InternalServerError("", err)
		}
		// checked before anything is sent, so no SMS credit is spent on a dead end
		if body.Purpose == purposeSignup && user != nil {
			return e.BadRequestError("این شماره قبلا ثبت‌نام کرده است؛ وارد شوید یا «فراموشی رمز» را بزنید", nil)
		}
		if body.Purpose == purposeReset && (user == nil || user.GetString("role") != "clinic") {
			return e.BadRequestError("حساب همکاری با این شماره پیدا نشد", nil)
		}
		if !loadSMSConfig().configured() {
			return e.Error(http.StatusServiceUnavailable, "ارسال پیامک هنوز راه‌اندازی نشده است؛ با آزمایشگاه تماس بگیرید", nil)
		}
		code := security.RandomStringWithAlphabet(codeLength, "0123456789")

		otpMu.Lock()
		old, had := otpStore[mobile]
		if had && time.Since(old.sentAt) < otpResendAfter && time.Now().Before(old.expires) {
			otpMu.Unlock()
			return e.TooManyRequestsError("کمی صبر کنید و دوباره تلاش کنید", nil)
		}
		if !allowSMS(mobile) {
			otpMu.Unlock()
			return e.TooManyRequestsError("تعداد درخواست کد زیاد است؛ یک ساعت دیگر تلاش کنید", nil)
		}
		otpStore[mobile] = &otpEntry{code: code, purpose: body.Purpose, expires: time.Now().Add(otpTTL), sentAt: time.Now()}
		otpMu.Unlock()

		// the panel is called without holding the lock: a slow panel must not block other users
		if err := sendSMS(mobile, code, body.Purpose); err != nil {
			e.App.Logger().Error("sms", "error", err.Error())
			otpMu.Lock()
			delete(otpStore, mobile)
			otpMu.Unlock()
			return e.Error(http.StatusBadGateway, "ارسال پیامک ناموفق بود؛ کمی بعد دوباره تلاش کنید", nil)
		}
		return e.JSON(http.StatusOK, map[string]any{"sent": true, "ttl": int(otpTTL.Seconds())})
	})

	g.POST("/verify", func(e *core.RequestEvent) error {
		var body struct {
			Mobile  string `json:"mobile"`
			Code    string `json:"code"`
			Purpose string `json:"purpose"`
		}
		if err := e.BindBody(&body); err != nil {
			return e.BadRequestError("درخواست نامعتبر است", err)
		}
		mobile := normalizeMobile(body.Mobile)
		code := normalizeMobile(body.Code)

		otpMu.Lock()
		entry, ok := otpStore[mobile]
		valid := false
		if ok {
			switch {
			case time.Now().After(entry.expires) || entry.attempts >= otpMaxAttempts || otpWrong.count(mobile) >= otpMaxWrongPerDay:
				delete(otpStore, mobile)
			case entry.purpose == body.Purpose:
				entry.attempts++
				valid = subtle.ConstantTimeCompare([]byte(entry.code), []byte(code)) == 1
				if valid {
					delete(otpStore, mobile)
				} else {
					otpWrong.add(mobile)
				}
			}
		}
		otpMu.Unlock()
		if !valid {
			return e.BadRequestError("کد وارد شده اشتباه یا منقضی شده است", nil)
		}

		claims := jwt.MapClaims{"typ": body.Purpose, "mobile": mobile}
		if body.Purpose == purposeReset {
			user, err := clinicByMobile(e.App, mobile)
			if err != nil || user == nil {
				return e.BadRequestError("حساب همکاری با این شماره پیدا نشد", err)
			}
			// ties the proof to the current password: it stops working once the password changes
			claims["key"] = security.SHA256(user.TokenKey())
		}
		proof, err := security.NewJWT(claims, proofKey, proofTTL)
		if err != nil {
			return e.InternalServerError("", err)
		}
		return e.JSON(http.StatusOK, map[string]any{"proof": proof})
	})

	g.POST("/reset-password", func(e *core.RequestEvent) error {
		var body struct {
			Mobile          string `json:"mobile"`
			Proof           string `json:"proof"`
			Password        string `json:"password"`
			PasswordConfirm string `json:"passwordConfirm"`
		}
		if err := e.BindBody(&body); err != nil {
			return e.BadRequestError("درخواست نامعتبر است", err)
		}
		mobile := normalizeMobile(body.Mobile)
		claims, err := security.ParseJWT(body.Proof, proofKey)
		if err != nil || claims["typ"] != purposeReset || claims["mobile"] != mobile {
			return e.BadRequestError("مهلت تغییر رمز تمام شده است؛ دوباره کد بگیرید", nil)
		}
		user, err := clinicByMobile(e.App, mobile)
		if err != nil || user == nil || user.GetString("role") != "clinic" || claims["key"] != security.SHA256(user.TokenKey()) {
			return e.BadRequestError("مهلت تغییر رمز تمام شده است؛ دوباره کد بگیرید", err)
		}
		if len([]rune(body.Password)) < minPasswordLen || len(body.Password) > 70 {
			return e.BadRequestError("رمز باید حداقل ۸ کاراکتر باشد", nil)
		}
		if body.Password != body.PasswordConfirm {
			return e.BadRequestError("تکرار رمز با رمز یکسان نیست", nil)
		}
		user.SetPassword(body.Password) // also signs out every other session
		if err := e.App.Save(user); err != nil {
			return e.BadRequestError("تغییر رمز ناموفق بود", err)
		}
		loginFailures.reset("users:" + user.Id)
		return apis.RecordAuthResponse(e, user, "password-reset", nil)
	})
}
