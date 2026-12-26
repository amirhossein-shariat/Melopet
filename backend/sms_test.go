package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSMSIRRequestAndFailure(t *testing.T) {
	answer := `{"status":1,"message":"ok"}`
	var got map[string]any
	var key, path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, path = r.Header.Get("X-API-KEY"), r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = io.WriteString(w, answer)
	}))
	defer srv.Close()
	smsIRBaseURL = srv.URL
	t.Setenv("MELOPET_SMS_PROVIDER", "smsir")
	t.Setenv("MELOPET_SMS_API_KEY", "k-123")
	t.Setenv("MELOPET_SMS_TEMPLATE", "100200")
	t.Setenv("MELOPET_SMS_PARAM", "")

	if err := sendSMS("09121234567", "4321"); err != nil {
		t.Fatal(err)
	}
	params := got["parameters"].([]any)[0].(map[string]any)
	if path != "/v1/send/verify" || key != "k-123" || got["mobile"] != "09121234567" || got["templateId"] != float64(100200) ||
		params["name"] != "Code" || params["value"] != "4321" {
		t.Fatalf("unexpected request: %s %s %v", path, key, got)
	}
	t.Setenv("MELOPET_SMS_TEMPLATE_RESET", "300400")
	if err := sendSMS("09121234567", "4321", purposeReset); err != nil || got["templateId"] != float64(300400) {
		t.Fatalf("reset must use its own template: %v %v", err, got)
	}
	if err := sendSMS("09121234567", "4321", purposeSignup); err != nil || got["templateId"] != float64(100200) {
		t.Fatalf("sign-up must use the main template: %v %v", err, got)
	}
	answer = `{"status":0,"message":"no credit"}`
	if err := sendSMS("09121234567", "4321"); err == nil || !strings.Contains(err.Error(), "no credit") {
		t.Fatalf("a refused message must be an error, got %v", err)
	}
}

func TestKavenegarRequestFailureAndNoKeyInErrors(t *testing.T) {
	answer := `{"return":{"status":200,"message":"ok"}}`
	var path, receptor, token, template string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		receptor, token, template = r.FormValue("receptor"), r.FormValue("token"), r.FormValue("template")
		_, _ = io.WriteString(w, answer)
	}))
	kavenegarBaseURL = srv.URL
	t.Setenv("MELOPET_SMS_PROVIDER", "kavenegar")
	t.Setenv("MELOPET_SMS_API_KEY", "SECRETKEY")
	t.Setenv("MELOPET_SMS_TEMPLATE", "melopet-login")

	if err := sendSMS("09121234567", "4321"); err != nil {
		t.Fatal(err)
	}
	if path != "/v1/SECRETKEY/verify/lookup.json" || receptor != "09121234567" || token != "4321" || template != "melopet-login" {
		t.Fatalf("unexpected request: %s %s %s %s", path, receptor, token, template)
	}
	answer = `{"return":{"status":418,"message":"no credit"}}`
	if err := sendSMS("09121234567", "4321"); err == nil {
		t.Fatal("a refused message must be an error")
	}
	srv.Close() // now unreachable: the error text is logged, so it must not carry the key
	err := sendSMS("09121234567", "4321")
	if err == nil || strings.Contains(err.Error(), "SECRETKEY") {
		t.Fatalf("got %v", err)
	}
}

func TestMisconfigurationIsReported(t *testing.T) {
	for _, c := range []smsConfig{
		{provider: "other", apiKey: "k", template: "1"},
		{provider: "smsir", apiKey: "k", template: "not-a-number"},
		{provider: "kavenegar", apiKey: "", template: "x"},
	} {
		if c.check() == nil {
			t.Errorf("%+v should be refused", c)
		}
	}
}

func TestSendCapsPerMobileAndWindow(t *testing.T) {
	smsSent, smsToday, otpWrong = newSlidingWindow(time.Hour), newSlidingWindow(24*time.Hour), newSlidingWindow(24*time.Hour)
	for i := 0; i < smsPerMobilePerHour; i++ {
		if !allowSMS("09120000001") {
			t.Fatalf("send %d should be allowed", i+1)
		}
	}
	if allowSMS("09120000001") {
		t.Fatal("the cap per mobile must apply")
	}
	if !allowSMS("09120000002") {
		t.Fatal("another mobile is not affected")
	}
	t.Setenv("MELOPET_SMS_HOURLY_LIMIT", "6")
	if allowSMS("09120000003") {
		t.Fatal("the server wide cap must apply")
	}
	w := newSlidingWindow(10 * time.Millisecond)
	w.add("a")
	time.Sleep(20 * time.Millisecond)
	if w.count("a") != 0 {
		t.Fatal("old events expire")
	}
}
