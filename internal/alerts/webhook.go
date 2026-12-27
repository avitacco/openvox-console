package alerts

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Webhook posts the message as JSON. Its format is documented in the
// vulnerability alerts guide.
var Webhook = Type{
	ID:          "webhook",
	DisplayName: "Webhook",
	Fields: []Field{
		{Name: "url", Label: "Address", Required: true, Help: "Receives a POST request with JSON for each message.",
			Validate: func(v string) error {
				u, err := url.Parse(v)
				if err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" {
					return errors.New("must be an http or https address")
				}
				if u.User != nil {
					return errors.New("must not contain a user name or password")
				}
				return nil
			}},
		{Name: "secret", Label: "Signing secret", Secret: true, Help: "Each request is signed with it, so that the receiver can check where it came from.",
			Validate: func(v string) error {
				if len(v) < 16 {
					return errors.New("must be at least 16 characters")
				}
				return nil
			}},
	},
	New: func(c Config, s Secrets, d Deps) (Sender, error) {
		return &webhook{address: c["url"], secret: s["secret"], deps: d, now: time.Now}, nil
	},
}

type webhook struct {
	address string
	secret  string
	deps    Deps
	now     func() time.Time
}

func (w *webhook) Send(ctx context.Context, m Message) error {
	body, err := json.Marshal(m)
	if err != nil {
		return permanent("encode message: %w", err)
	}
	timestamp := strconv.FormatInt(w.now().Unix(), 10)
	header := http.Header{}
	header.Set("X-OpenVox-Event-Id", m.ID)
	header.Set("X-OpenVox-Timestamp", timestamp)
	if w.secret != "" {
		header.Set("X-OpenVox-Signature", "v1="+sign(w.secret, timestamp, body))
	}
	return post(ctx, w.deps.HTTPClient, w.address, header, body)
}

func sign(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}
