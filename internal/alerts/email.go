package alerts

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"html/template"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // the container image has no time zone files
)

// Email sends through a mail server, at once or as a daily digest.
var Email = Type{
	ID:          "email",
	DisplayName: "Email",

	CredentialsFor: "host",
	Fields: []Field{
		{Name: "host", Label: "Mail server", Required: true, Validate: func(v string) error {
			if strings.ContainsAny(v, " /:@\r\n\t") && net.ParseIP(v) == nil {
				return errors.New("must be a host name without a port")
			}
			return nil
		}},
		{Name: "port", Label: "Port", Default: "587", Validate: func(v string) error {
			if n, err := strconv.Atoi(v); err != nil || n < 1 || n > 65535 {
				return errors.New("must be a number from 1 to 65535")
			}
			return nil
		}},
		{Name: "security", Label: "Encryption", Default: "starttls", Help: "STARTTLS usually goes with port 587, TLS with port 465.",
			Options: []Option{{"starttls", "STARTTLS"}, {"tls", "TLS"}, {"none", "None"}}},
		{Name: "username", Label: "User name", Help: "Leave empty for a server that needs no sign-in."},
		{Name: "password", Label: "Password", Secret: true},
		{Name: "from", Label: "From", Required: true, Validate: func(v string) error {
			if _, err := mail.ParseAddress(v); err != nil {
				return errors.New("must be an email address")
			}
			return nil
		}},
		{Name: "to", Label: "To", Required: true, Help: "One or more addresses, separated by commas.", Validate: func(v string) error {
			if _, err := mail.ParseAddressList(v); err != nil {
				return errors.New("must be email addresses separated by commas")
			}
			return nil
		}},
		{Name: "schedule", Label: "Send", Default: "immediate", Options: []Option{{"immediate", "At once"}, {"digest", "Once a day"}}},
		{Name: "digestTime", Label: "Time of day", Default: "08:00", Help: "For once a day.", Validate: func(v string) error {
			if _, err := time.Parse("15:04", v); err != nil {
				return errors.New("must be a time such as 08:00")
			}
			return nil
		}},
		{Name: "timeZone", Label: "Time zone", Default: "UTC", Help: "For once a day, such as Europe/Amsterdam.", Validate: func(v string) error {
			if _, err := time.LoadLocation(v); err != nil || v == "Local" {
				return errors.New("must be a time zone name such as Europe/Amsterdam")
			}
			return nil
		}},
	},
	Check: func(c Config, hasSecret func(string) bool) map[string]string {
		switch {
		case hasSecret("password") && c["security"] == "none":
			return map[string]string{"security": "must be TLS or STARTTLS: a password is never sent unencrypted"}
		case hasSecret("password") && c["username"] == "":
			return map[string]string{"username": "is required with a password"}
		case !hasSecret("password") && c["username"] != "":
			return map[string]string{"password": "is required with a user name"}
		}
		return nil
	},
	HoldUntil: func(c Config, now time.Time) time.Time {
		if c["schedule"] != "digest" {
			return now
		}
		return nextDigest(c["digestTime"], c["timeZone"], now)
	},
	New: func(c Config, s Secrets, d Deps) (Sender, error) {
		from, err := mail.ParseAddress(c["from"])
		if err != nil {
			return nil, fmt.Errorf("sender address: %w", err)
		}
		to, err := mail.ParseAddressList(c["to"])
		if err != nil {
			return nil, fmt.Errorf("recipient addresses: %w", err)
		}
		return &email{config: c, password: s["password"], from: from, to: to, deps: d, now: time.Now}, nil
	},
}

// nextDigest is the next time after now that clock shows in zone. When the
// clocks change over that time, it is still once that day.
func nextDigest(clock, zone string, now time.Time) time.Time {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		loc = time.UTC
	}
	at, err := time.Parse("15:04", clock)
	if err != nil {
		at = time.Time{}
	}
	local := now.In(loc)
	for day := 0; ; day++ {
		next := time.Date(local.Year(), local.Month(), local.Day()+day, at.Hour(), at.Minute(), 0, 0, loc)
		if next.After(now) {
			return next
		}
	}
}

type email struct {
	config   Config
	password string
	from     *mail.Address
	to       []*mail.Address
	deps     Deps
	now      func() time.Time
	// tls is set by tests, to trust their server.
	tls *tls.Config
}

// section is a part of a mail: one message, or one heading of a digest.
type section struct {
	Title string
	URL   string
	Facts []fact
	Items []item
	More  int
}

type item struct{ Text, URL string }

func (e *email) Send(ctx context.Context, m Message) error {
	return e.send(ctx, m.ID, title(m), []section{{Title: title(m), URL: m.URL, Facts: facts(m)}})
}

// digestItems is how many lines a digest lists under one heading.
const digestItems = 100

func (e *email) SendDigest(ctx context.Context, messages []Message, active int) error {
	headings := []struct {
		title string
		types []string
	}{
		{"Started", []string{TypeStarted, TypeManyStarted, TypeSummary}},
		{"Severity raised", []string{TypeChanged, TypeManyChanged}},
		{"Can no longer be confirmed", []string{TypeUnconfirmed, TypeManyUnconfirmed}},
		{"Ended", []string{TypeEnded, TypeManyEnded}},
	}
	var sections []section
	var totals []string
	for _, h := range headings {
		s := section{}
		total := 0
		for _, m := range messages {
			if !slices.Contains(h.types, m.Type) {
				continue
			}
			if m.Summary != nil {
				total += m.Summary.Total
			} else {
				total++
			}
			if len(s.Items) == digestItems {
				s.More++
				continue
			}
			text := title(m)
			if name := oneLine(ruleName(m)); name != "" && m.Type != TypeSummary {
				text += " (rule: " + name + ")"
			}
			s.Items = append(s.Items, item{text, m.URL})
		}
		if len(s.Items) > 0 {
			s.Title = fmt.Sprintf("%s: %d", h.title, total)
			sections = append(sections, s)
			totals = append(totals, fmt.Sprintf("%d %s", total, strings.ToLower(h.title)))
		}
	}
	if len(sections) == 0 {
		return nil
	}
	sections = append(sections, section{Title: fmt.Sprintf("Still active: %d", active)})
	return e.send(ctx, messages[0].ID, fmt.Sprintf("Vulnerability alerts: %s, %d still active", strings.Join(totals, ", "), active), sections)
}

func (e *email) send(ctx context.Context, id, subject string, sections []section) error {
	body, err := e.compose(id, subject, sections)
	if err != nil {
		return permanent("compose mail: %w", err)
	}
	err = e.deliver(ctx, body)
	var answer *textproto.Error
	if errors.As(err, &answer) && answer.Code >= 500 {
		return &PermanentError{Err: err}
	}
	return err
}

func (e *email) deliver(ctx context.Context, body []byte) error {
	host := e.config["host"]
	config := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	if e.tls != nil {
		config = e.tls.Clone()
		config.ServerName = host
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(host, e.config["port"]))
	if err != nil {
		return fmt.Errorf("could not connect to the mail server: %w", err)
	}
	defer conn.Close()
	// net/smtp knows no context.
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })
	defer stop()

	encrypted := false
	if e.config["security"] == "tls" {
		secured := tls.Client(conn, config)
		if err := secured.HandshakeContext(ctx); err != nil {
			return fmt.Errorf("could not set up TLS with the mail server: %w", err)
		}
		conn, encrypted = secured, true
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return fmt.Errorf("the mail server did not greet: %w", err)
	}
	if err := client.Hello(e.domain()); err != nil {
		return fmt.Errorf("the mail server refused the greeting: %w", err)
	}
	if e.config["security"] == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return permanent("the mail server does not offer STARTTLS, so nothing was sent")
		}
		if err := client.StartTLS(config); err != nil {
			return fmt.Errorf("could not set up TLS with the mail server: %w", err)
		}
		encrypted = true
	}
	if e.password != "" {
		if !encrypted {
			return permanent("the connection is not encrypted, so the password was not sent")
		}
		if err := e.signIn(client, host); err != nil {
			return err
		}
	}
	if err := client.Mail(e.from.Address); err != nil {
		return fmt.Errorf("the mail server refused the sender: %w", err)
	}
	for _, to := range e.to {
		if err := client.Rcpt(to.Address); err != nil {
			return fmt.Errorf("the mail server refused the recipient %s: %w", to.Address, err)
		}
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("the mail server refused the mail: %w", err)
	}
	if _, err := w.Write(body); err != nil {
		return fmt.Errorf("send mail: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("the mail server refused the mail: %w", err)
	}
	// Accepted: a failure to say goodbye must not send it again.
	_ = client.Quit()
	return nil
}

func (e *email) signIn(client *smtp.Client, host string) error {
	ok, offered := client.Extension("AUTH")
	if !ok {
		return permanent("the mail server does not accept a sign-in")
	}
	methods := strings.Fields(strings.ToUpper(offered))
	var auth smtp.Auth
	switch {
	case slices.Contains(methods, "PLAIN"):
		auth = smtp.PlainAuth("", e.config["username"], e.password, host)
	case slices.Contains(methods, "LOGIN"):
		auth = &loginAuth{username: e.config["username"], password: e.password}
	default:
		return permanent("the mail server offers no way of signing in with a password")
	}
	err := client.Auth(auth)
	var answer *textproto.Error
	if errors.As(err, &answer) {
		// Only the code: a server can repeat what it was sent.
		if answer.Code >= 500 {
			return permanent("the mail server refused the user name or password (%d)", answer.Code)
		}
		return fmt.Errorf("the mail server could not check the sign-in (%d)", answer.Code)
	}
	if err != nil {
		return fmt.Errorf("sign in to the mail server: %w", err)
	}
	return nil
}

// loginAuth is the LOGIN method, the only one some Exchange servers offer.
// signIn uses it on encrypted connections only.
type loginAuth struct {
	username, password string
	step               int
}

func (a *loginAuth) Start(*smtp.ServerInfo) (string, []byte, error) { return "LOGIN", nil, nil }

func (a *loginAuth) Next(_ []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	a.step++
	switch a.step {
	case 1:
		return []byte(a.username), nil
	case 2:
		return []byte(a.password), nil
	}
	return nil, errors.New("unexpected question")
}

func (e *email) domain() string {
	_, domain, _ := strings.Cut(e.from.Address, "@")
	return domain
}

func (e *email) compose(id, subject string, sections []section) ([]byte, error) {
	var parts bytes.Buffer
	mw := multipart.NewWriter(&parts)
	var html bytes.Buffer
	if err := mailHTML.Execute(&html, sections); err != nil {
		return nil, err
	}
	for _, p := range []struct{ kind, body string }{{"text/plain", mailText(sections)}, {"text/html", html.String()}} {
		w, err := mw.CreatePart(textproto.MIMEHeader{
			"Content-Type": {p.kind + "; charset=utf-8"}, "Content-Transfer-Encoding": {"quoted-printable"}})
		if err != nil {
			return nil, err
		}
		q := quotedprintable.NewWriter(w)
		if _, err := q.Write([]byte(p.body)); err != nil {
			return nil, err
		}
		if err := q.Close(); err != nil {
			return nil, err
		}
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}

	recipients := make([]string, 0, len(e.to))
	for _, to := range e.to {
		recipients = append(recipients, to.String())
	}
	var out bytes.Buffer
	for _, h := range [][2]string{
		{"From", e.from.String()},
		{"To", strings.Join(recipients, ",\r\n ")},
		{"Subject", mime.QEncoding.Encode("utf-8", shorten("[OpenVox] "+oneLine(subject), 200))},
		{"Date", e.now().Format(time.RFC1123Z)},
		// The same when sent again, so that a mail server can drop it.
		{"Message-ID", "<" + id + "@" + e.domain() + ">"},
		{"Auto-Submitted", "auto-generated"},
		{"MIME-Version", "1.0"},
		{"Content-Type", "multipart/alternative; boundary=" + mw.Boundary()},
	} {
		out.WriteString(h[0] + ": " + h[1] + "\r\n")
	}
	out.WriteString("\r\n")
	out.Write(parts.Bytes())
	return out.Bytes(), nil
}

func mailText(sections []section) string {
	var b strings.Builder
	for i, s := range sections {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(s.Title + "\n")
		for _, f := range s.Facts {
			b.WriteString(f.Label + ": " + f.Value + "\n")
		}
		for _, it := range s.Items {
			b.WriteString("- " + it.Text + "\n")
			if it.URL != "" {
				b.WriteString("  " + it.URL + "\n")
			}
		}
		if s.More > 0 {
			fmt.Fprintf(&b, "and %d more\n", s.More)
		}
		if s.URL != "" {
			b.WriteString("\n" + s.URL + "\n")
		}
	}
	return b.String()
}

var mailHTML = template.Must(template.New("mail").Parse(`<!DOCTYPE html>
<html lang="en"><body style="font-family: sans-serif">
{{range .}}<h2 style="font-size: 1.1em">{{.Title}}</h2>
{{if .Facts}}<table>{{range .Facts}}<tr><th align="left" valign="top">{{.Label}}</th><td>{{.Value}}</td></tr>
{{end}}</table>{{end}}
{{if .Items}}<ul>{{range .Items}}<li>{{if .URL}}<a href="{{.URL}}">{{.Text}}</a>{{else}}{{.Text}}{{end}}</li>
{{end}}</ul>{{end}}
{{if .More}}<p>and {{.More}} more</p>{{end}}
{{if .URL}}<p><a href="{{.URL}}">Open in OpenVox Console</a></p>{{end}}
{{end}}</body></html>
`))
