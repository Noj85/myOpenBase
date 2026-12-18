package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/smtp"
	"strings"
	"time"
)

// Settings is one webhook and an optional mail account.
type Settings struct {
	Webhook  string
	Host     string
	Port     int
	User     string
	Password string
	From     string
	To       string
}

// Send delivers one event unless the same event was sent within the last hour.
func Send(ctx context.Context, now time.Time, settings Settings, event, message string, allowed func(string, time.Time) (bool, error), mark func(string, time.Time) error) error {
	if settings.Webhook == "" && settings.Host == "" {
		return nil
	}
	ok, err := allowed(event, now)
	if err != nil || !ok {
		return err
	}
	if settings.Webhook != "" {
		body, _ := json.Marshal(map[string]string{"event": event, "message": message})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, settings.Webhook, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		client := &http.Client{Timeout: 15 * time.Second}
		res, err := client.Do(req)
		if err != nil {
			return err
		}
		res.Body.Close()
		if res.StatusCode >= 300 {
			return fmt.Errorf("webhook returned %s", res.Status)
		}
	}
	if settings.Host != "" && settings.To != "" {
		if err := sendMail(settings, event, message); err != nil {
			return err
		}
	}
	return mark(event, now)
}

func sendMail(settings Settings, event, message string) error {
	addr := fmt.Sprintf("%s:%d", settings.Host, settings.Port)
	from := settings.From
	if from == "" {
		from = settings.User
	}
	body := strings.Join([]string{
		"From: " + from,
		"To: " + settings.To,
		"Subject: myOpenBase: " + event,
		"",
		message,
	}, "\r\n")
	var auth smtp.Auth
	if settings.User != "" {
		auth = smtp.PlainAuth("", settings.User, settings.Password, settings.Host)
	}
	return smtp.SendMail(addr, auth, from, []string{settings.To}, []byte(body))
}
