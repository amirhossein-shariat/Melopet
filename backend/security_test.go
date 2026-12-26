package main

// The server is attacked the way a stranger or a dishonest clinic would, over real HTTP.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
)

type testServer struct {
	t     *testing.T
	app   core.App
	url   string
	codes map[string]string // what the SMS panel received, per mobile
}

func newTestServer(t *testing.T) *testServer {
	s := &testServer{t: t, codes: map[string]string{}}
	panel := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Mobile     string `json:"mobile"`
			Parameters []struct {
				Value string `json:"value"`
			} `json:"parameters"`
		}
		_ = json.NewDecoder(r.Body).Decode(&b)
		s.codes[b.Mobile] = b.Parameters[0].Value
		_, _ = io.WriteString(w, `{"status":1}`)
	}))
	t.Cleanup(panel.Close)
	t.Setenv("MELOPET_ADMIN_PASSWORD", "Admin-Pass-123")
	t.Setenv("MELOPET_SMS_PROVIDER", "smsir")
	t.Setenv("MELOPET_SMS_API_KEY", "k")
	t.Setenv("MELOPET_SMS_TEMPLATE", "1")
	t.Setenv("MELOPET_SMS_BASE_URL", panel.URL)
	smsSent, smsToday, otpWrong = newSlidingWindow(time.Hour), newSlidingWindow(24*time.Hour), newSlidingWindow(24*time.Hour)
	loginFailures = newSlidingWindow(loginWindow)

	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir(), HideStartBanner: true})
	setup(app)
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })
	if err := app.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	router, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	event := new(core.ServeEvent)
	event.App, event.Router = app, router
	err = app.OnServe().Trigger(event, func(e *core.ServeEvent) error {
		mux, err := e.Router.BuildMux()
		if err != nil {
			return err
		}
		srv := httptest.NewServer(mux)
		t.Cleanup(srv.Close)
		s.url = srv.URL
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s.app = app
	return s
}

type upload struct{ field, name, content string }

// call sends a request; body is JSON, or multipart when files are given.
func (s *testServer) call(method, path, token string, body map[string]any, files ...upload) (int, map[string]any, []byte) {
	var reader io.Reader
	contentType := ""
	if len(files) > 0 {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		payload, _ := json.Marshal(body)
		_ = w.WriteField("@jsonPayload", string(payload))
		for _, f := range files {
			part, _ := w.CreateFormFile(f.field, f.name)
			_, _ = io.WriteString(part, f.content)
		}
		_ = w.Close()
		reader, contentType = &buf, w.FormDataContentType()
	} else if body != nil {
		raw, _ := json.Marshal(body)
		reader, contentType = bytes.NewReader(raw), "application/json"
	}
	req, _ := http.NewRequest(method, s.url+path, reader)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		req.Header.Set("Authorization", token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return res.StatusCode, out, raw
}

func (s *testServer) items(path, token string) []map[string]any {
	_, out, _ := s.call("GET", path, token, nil)
	list, _ := out["items"].([]any)
	res := []map[string]any{}
	for _, i := range list {
		res = append(res, i.(map[string]any))
	}
	return res
}

func (s *testServer) signIn(identity, password string) string {
	_, out, _ := s.call("POST", "/api/collections/users/auth-with-password", "", map[string]any{"identity": identity, "password": password})
	token, _ := out["token"].(string)
	if token == "" {
		s.t.Fatalf("cannot sign in %s: %v", identity, out)
	}
	return token
}

// clinic signs up through the real flow and is approved by the admin.
func (s *testServer) clinic(mobile, admin string) (token, id string) {
	s.call("POST", "/api/melopet/auth/request-code", "", map[string]any{"mobile": mobile, "purpose": "signup"})
	_, v, _ := s.call("POST", "/api/melopet/auth/verify", "", map[string]any{"mobile": mobile, "code": s.codes[mobile], "purpose": "signup"})
	st, u, _ := s.call("POST", "/api/collections/users/records", "", map[string]any{
		"mobile": mobile, "otp_proof": v["proof"], "password": "clinic-pass-1", "passwordConfirm": "clinic-pass-1",
		"clinic_name": "k" + mobile[7:], "location": map[string]any{"lat": 35.72, "lon": 51.33},
	})
	if st != 200 {
		s.t.Fatalf("sign-up %s: %v", mobile, u)
	}
	id = u["id"].(string)
	s.call("PATCH", "/api/collections/users/records/"+id, admin, map[string]any{"approved": true})
	return s.signIn(mobile, "clinic-pass-1"), id
}

func TestAttacks(t *testing.T) {
	s := newTestServer(t)
	admin := s.signIn("melopet", "Admin-Pass-123")
	alice, aliceID := s.clinic("09120000011", admin)
	mallory, malloryID := s.clinic("09120000022", admin)

	_, catalog, raw := s.call("GET", "/api/melopet/catalog", alice, nil)
	_ = catalog
	var tests []map[string]any
	_ = json.Unmarshal(raw, &tests)
	st, order, _ := s.call("POST", "/api/melopet/orders", alice, map[string]any{
		"tests": []any{tests[0]["id"]}, "pet_name": "ملو", "species": "dog", "owner_name": "صاحب", "history_voice_seconds": 2,
	}, upload{"history_voice", "h.m4a", "\x00\x01\x02\x03voice"})
	if st != 200 {
		t.Fatalf("order: %v", order)
	}
	_, conv, _ := s.call("GET", "/api/melopet/chat/conversation", alice, nil)
	_, secret, _ := s.call("POST", "/api/collections/messages/records", alice,
		map[string]any{"conversation": conv["id"], "sender": aliceID, "text": "private words"},
		upload{"file", "x.html", "<script>alert(1)</script>"})

	t.Run("a stranger sees nothing without signing in", func(t *testing.T) {
		for _, col := range []string{"users", "orders", "tests", "payments", "messages", "conversations", "notifications", "promotions", "settings"} {
			if n := len(s.items("/api/collections/"+col+"/records", "")); n != 0 {
				t.Errorf("anonymous reads %d rows of %s", n, col)
			}
		}
	})

	t.Run("notifications cannot be changed or deleted by strangers or other clinics", func(t *testing.T) {
		rows := s.items("/api/collections/notifications/records?perPage=100", admin)
		var broadcast string
		for _, r := range rows {
			if r["user"] == "" && r["audience"] == "admins" {
				broadcast = r["id"].(string)
			}
		}
		if broadcast == "" {
			t.Fatal("expected an admin notification")
		}
		path := "/api/collections/notifications/records/" + broadcast
		for _, token := range []string{"", mallory} {
			if st, _, _ := s.call("PATCH", path, token, map[string]any{"audience": "clinics"}); st == 200 {
				t.Errorf("re-targeted an admin notification (token set: %v)", token != "")
			}
			if st, _, _ := s.call("DELETE", path, token, nil); st < 300 {
				t.Errorf("deleted an admin notification (token set: %v)", token != "")
			}
		}
		for _, r := range s.items("/api/collections/notifications/records?perPage=100", mallory) {
			if r["audience"] == "admins" {
				t.Errorf("a clinic reads an admin notification: %v", r["title"])
			}
		}
	})

	t.Run("a clinic cannot promote itself", func(t *testing.T) {
		for _, body := range []map[string]any{
			{"role": "admin"}, {"role+": "admin"}, {"+role": "admin"}, {"approved": true}, {"username": "root"},
			{"username:autogenerate": "root"}, {"mobile": "09129999999"}, {"verified": true},
		} {
			s.call("PATCH", "/api/collections/users/records/"+malloryID, mallory, body)
		}
		_, me, _ := s.call("GET", "/api/collections/users/records/"+malloryID, admin, nil)
		if me["role"] != "clinic" || me["username"] != "" || me["mobile"] != "09120000022" || me["verified"] == true {
			t.Errorf("account changed: %v %v %v %v", me["role"], me["username"], me["mobile"], me["verified"])
		}
	})

	t.Run("one clinic cannot reach another's data", func(t *testing.T) {
		for _, path := range []string{
			"/api/collections/orders/records/" + order["id"].(string),
			"/api/collections/messages/records/" + secret["id"].(string),
			"/api/collections/conversations/records/" + conv["id"].(string),
			"/api/collections/users/records/" + aliceID,
		} {
			if st, _, _ := s.call("GET", path, mallory, nil); st == 200 {
				t.Errorf("read %s", path)
			}
		}
		if st, _, _ := s.call("POST", "/api/melopet/orders/"+order["id"].(string)+"/cancel", mallory, map[string]any{}); st == 200 {
			t.Error("cancelled another clinic's order")
		}
		_, own, _ := s.call("GET", "/api/melopet/chat/conversation", mallory, nil)
		st, _, _ := s.call("POST", "/api/collections/messages/records", mallory,
			map[string]any{"conversation": own["id"], "sender": malloryID, "text": "quote", "reply_to": secret["id"]})
		if st == 200 {
			t.Error("quoted another clinic's message into its own chat")
		}
	})

	t.Run("private files need the owner's short-lived file token", func(t *testing.T) {
		files := map[string]string{
			"voice history": fmt.Sprintf("/api/files/orders/%s/%s", order["id"], order["history_voice"]),
			"chat file":     fmt.Sprintf("/api/files/messages/%s/%s", secret["id"], secret["file"]),
		}
		fileToken := func(token string) string {
			_, out, _ := s.call("POST", "/api/files/token", token, map[string]any{})
			v, _ := out["token"].(string)
			return url.QueryEscape(v)
		}
		for name, path := range files {
			if st, _, _ := s.call("GET", path, "", nil); st == 200 {
				t.Errorf("%s is public", name)
			}
			if st, _, _ := s.call("GET", path+"?token="+fileToken(mallory), "", nil); st == 200 {
				t.Errorf("%s opens with another clinic's token", name)
			}
			for who, token := range map[string]string{"owner": alice, "admin": admin} {
				if st, _, _ := s.call("GET", path+"?token="+fileToken(token), "", nil); st != 200 {
					t.Errorf("%s: the %s gets %d", name, who, st)
				}
			}
		}
	})

	t.Run("anonymous writes are refused, not crashed", func(t *testing.T) {
		for _, col := range []string{"payments", "messages", "orders", "notifications", "promotions"} {
			st, _, _ := s.call("POST", "/api/collections/"+col+"/records", "", map[string]any{"clinic": "", "amount": 5, "sender": "", "text": "x", "title": "x"})
			if st < 400 || st >= 500 {
				t.Errorf("%s: %d", col, st)
			}
		}
	})

	t.Run("management endpoints are closed to clinics", func(t *testing.T) {
		for _, path := range []string{"/api/logs", "/api/backups", "/api/settings", "/api/collections", "/api/melopet/admin/stats"} {
			if st, _, _ := s.call("GET", path, mallory, nil); st == 200 {
				t.Errorf("clinic opens %s", path)
			}
		}
	})

	t.Run("guessing the SMS code is limited per day", func(t *testing.T) {
		const mobile = "09120000011"
		compared := func() int { return otpWrong.count(mobile) }
		for i := 0; i < 12; i++ {
			otpMu.Lock()
			delete(otpStore, mobile) // as if the resend pause had passed
			otpMu.Unlock()
			smsSent = newSlidingWindow(time.Hour) // as if the hourly send cap had passed
			s.call("POST", "/api/melopet/auth/request-code", "", map[string]any{"mobile": mobile, "purpose": "reset"})
			right := s.codes[mobile]
			if len(right) != codeLength {
				t.Fatalf("code %q", right)
			}
			wrong := strings.Repeat("0", codeLength)
			if wrong == right {
				wrong = strings.Repeat("1", codeLength)
			}
			for j := 0; j < otpMaxAttempts; j++ {
				s.call("POST", "/api/melopet/auth/verify", "", map[string]any{"mobile": mobile, "code": wrong, "purpose": "reset"})
			}
		}
		if compared() > otpMaxWrongPerDay {
			t.Errorf("%d wrong guesses in one day", compared())
		}
		if st, _, _ := s.call("POST", "/api/melopet/auth/request-code", "", map[string]any{"mobile": mobile, "purpose": "reset"}); st != 429 {
			t.Errorf("a new code is still sent after too many wrong guesses (%d)", st)
		}
		// and even a right code is no longer accepted for the rest of the day
		otpMu.Lock()
		otpStore[mobile] = &otpEntry{code: "12345", purpose: purposeReset, expires: time.Now().Add(time.Minute)}
		otpMu.Unlock()
		if st, _, _ := s.call("POST", "/api/melopet/auth/verify", "", map[string]any{"mobile": mobile, "code": "12345", "purpose": "reset"}); st == 200 {
			t.Error("code accepted while locked")
		}
	})

	t.Run("repeated wrong passwords lock the account", func(t *testing.T) {
		last := 0
		for i := 0; i <= loginMaxFailures; i++ {
			last, _, _ = s.call("POST", "/api/collections/users/auth-with-password", "",
				map[string]any{"identity": "09120000022", "password": "wrong-pass-1"})
		}
		if last != 429 {
			t.Errorf("got %d", last)
		}
	})

	t.Run("one account cannot flood the lab", func(t *testing.T) {
		_, own, _ := s.call("GET", "/api/melopet/chat/conversation", mallory, nil)
		last := 0
		for i := 0; i <= filesPerHour; i++ {
			last, _, _ = s.call("POST", "/api/collections/messages/records", mallory,
				map[string]any{"conversation": own["id"], "sender": malloryID}, upload{"file", "a.txt", "x"})
		}
		if last != 429 {
			t.Errorf("got %d", last)
		}
	})
}
