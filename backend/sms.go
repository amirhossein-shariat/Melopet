package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// SMS delivery of the login code through an Iranian SMS panel. Configure with env vars:
//
//	MELOPET_SMS_PROVIDER   smsir | kavenegar
//	MELOPET_SMS_API_KEY    the panel's API key (secret)
//	MELOPET_SMS_TEMPLATE   smsir: numeric template id · kavenegar: template name
//	MELOPET_SMS_TEMPLATE_RESET  optional: another template for "forgot password"
//	MELOPET_SMS_PARAM      smsir only: the template's parameter name (default "Code")
//
//	MELOPET_SMS_BASE_URL   only for automated tests: another address for the panel's API
//
// Both send a pre-approved "verification" template, which is what panels require for OTP codes.

var (
	smsIRBaseURL     = "https://api.sms.ir"
	kavenegarBaseURL = "https://api.kavenegar.com"
	smsClient        = &http.Client{Timeout: 12 * time.Second}
)

type smsConfig struct {
	provider, apiKey, template, param, baseURL string
	resetTemplate                              string
}

func (c smsConfig) base(official string) string {
	if c.baseURL != "" {
		return c.baseURL
	}
	return official
}

func loadSMSConfig() smsConfig {
	c := smsConfig{
		provider: strings.ToLower(strings.TrimSpace(os.Getenv("MELOPET_SMS_PROVIDER"))),
		apiKey:   strings.TrimSpace(os.Getenv("MELOPET_SMS_API_KEY")),
		template: strings.TrimSpace(os.Getenv("MELOPET_SMS_TEMPLATE")),
		param:    strings.TrimSpace(os.Getenv("MELOPET_SMS_PARAM")),

		resetTemplate: strings.TrimSpace(os.Getenv("MELOPET_SMS_TEMPLATE_RESET")),
		baseURL:       strings.TrimRight(strings.TrimSpace(os.Getenv("MELOPET_SMS_BASE_URL")), "/"),
	}
	if c.param == "" {
		c.param = "Code"
	}
	return c
}

func (c smsConfig) configured() bool { return c.provider != "" }

// check reports a configuration mistake, so it shows up in the log at start-up and not only
// when the first clinic tries to sign in.
func (c smsConfig) check() error {
	switch c.provider {
	case "smsir":
		if _, err := strconv.Atoi(c.template); err != nil {
			return fmt.Errorf("MELOPET_SMS_TEMPLATE must be the numeric SMS.ir template id")
		}
		if _, err := strconv.Atoi(c.resetTemplate); c.resetTemplate != "" && err != nil {
			return fmt.Errorf("MELOPET_SMS_TEMPLATE_RESET must be the numeric SMS.ir template id")
		}
	case "kavenegar":
		if c.template == "" {
			return fmt.Errorf("MELOPET_SMS_TEMPLATE must be the Kavenegar template name")
		}
	default:
		return fmt.Errorf("MELOPET_SMS_PROVIDER must be smsir or kavenegar")
	}
	if c.apiKey == "" {
		return fmt.Errorf("MELOPET_SMS_API_KEY is empty")
	}
	return nil
}

// sendSMS delivers the login code to the mobile number.
func sendSMS(mobile, code string, purpose ...string) error {
	c := loadSMSConfig()
	if !c.configured() {
		return errSMSNotConfigured
	}
	if err := c.check(); err != nil {
		return err
	}
	if len(purpose) > 0 && purpose[0] == purposeReset && c.resetTemplate != "" {
		c.template = c.resetTemplate
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	if c.provider == "smsir" {
		return sendSMSIR(ctx, c, mobile, code)
	}
	return sendKavenegar(ctx, c, mobile, code)
}

func sendSMSIR(ctx context.Context, c smsConfig, mobile, code string) error {
	id, _ := strconv.Atoi(c.template)
	body, err := json.Marshal(map[string]any{
		"mobile":     mobile,
		"templateId": id,
		"parameters": []map[string]string{{"name": c.param, "value": code}},
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base(smsIRBaseURL)+"/v1/send/verify", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("X-API-KEY", c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	var out struct {
		Status  int    `json:"status"`
		Message string `json:"message"`
	}
	httpStatus, err := doSMS(req, &out)
	if err != nil {
		return err
	}
	if httpStatus != http.StatusOK || out.Status != 1 {
		return fmt.Errorf("sms.ir: http %d, status %d: %s", httpStatus, out.Status, out.Message)
	}
	return nil
}

func sendKavenegar(ctx context.Context, c smsConfig, mobile, code string) error {
	form := url.Values{"receptor": {mobile}, "token": {code}, "template": {c.template}}
	endpoint := c.base(kavenegarBaseURL) + "/v1/" + url.PathEscape(c.apiKey) + "/verify/lookup.json"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("kavenegar: cannot build the request") // the URL holds the API key
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	var out struct {
		Return struct {
			Status  int    `json:"status"`
			Message string `json:"message"`
		} `json:"return"`
	}
	httpStatus, err := doSMS(req, &out)
	if err != nil {
		return err
	}
	if httpStatus != http.StatusOK || out.Return.Status != http.StatusOK {
		return fmt.Errorf("kavenegar: http %d, status %d: %s", httpStatus, out.Return.Status, out.Return.Message)
	}
	return nil
}

// doSMS performs the request and decodes the JSON answer. Errors never include the request URL,
// because Kavenegar puts the API key in it and these errors are written to the server log.
func doSMS(req *http.Request, out any) (int, error) {
	res, err := smsClient.Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			return 0, fmt.Errorf("sms panel unreachable: %w", urlErr.Err)
		}
		return 0, fmt.Errorf("sms panel unreachable")
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	if err != nil {
		return res.StatusCode, err
	}
	_ = json.Unmarshal(raw, out) // a non-JSON error page leaves the status fields at zero → failure
	return res.StatusCode, nil
}
