package controllers

// security.go: request protection, rate limiting, email (verification and password reset),
// the hardened M-Pesa callback, the legal pages and friendly error pages.

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"math"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"aeroprep/models"
	"aeroprep/payments"

	"github.com/beego/beego/v2/client/orm"
	"github.com/beego/beego/v2/server/web"
	"github.com/beego/beego/v2/server/web/context"
	"golang.org/x/crypto/bcrypt"
)

// cfg reads a setting from conf/app.conf, or returns def when it is empty.
func cfg(key, def string) string {
	if v, _ := web.AppConfig.String(key); v != "" {
		return v
	}
	return def
}

func siteURL() string { return strings.TrimRight(cfg("siteurl", "http://localhost:8080"), "/") }

// trustedProxy is true when the app runs behind a reverse proxy that sets
// X-Forwarded-* headers. Only then are those headers honoured.
func trustedProxy() bool { return cfg("trustedproxy", "") != "" }

// clientIP returns the address of the peer making the request.
//
// It deliberately ignores X-Real-IP / X-Forwarded-For unless trustedproxy is set:
// Beego's Ctx.Input.IP() returns those headers when present, so any direct client
// can spoof its address and defeat the IP-keyed rate limits and the M-Pesa
// allowlist.
func clientIP(r *http.Request) string {
	if trustedProxy() {
		if ip := r.Header.Get("X-Real-IP"); ip != "" {
			return strings.TrimSpace(ip)
		}
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			return strings.TrimSpace(strings.Split(xff, ",")[0])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ---------- headers, cross-site request check, error pages ----------

// SecurityFilters must be called once from main(), before web.Run().
func SecurityFilters() {
	web.InsertFilter("*", web.BeforeRouter, func(ctx *context.Context) {
		h := ctx.ResponseWriter.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "SAMEORIGIN")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Content-Security-Policy",
			"default-src 'self'; "+
				"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; "+
				"font-src https://fonts.gstatic.com; "+
				"script-src 'self' 'unsafe-inline'; "+
				"img-src 'self' data:; "+
				"frame-src 'self'; frame-ancestors 'self'; "+
				"object-src 'none'; base-uri 'self'; form-action 'self'")
		if ctx.Request.TLS != nil || ctx.Request.Header.Get("X-Forwarded-Proto") == "https" {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		// Every form post must come from our own pages (blocks cross-site request
		// forgery); Safaricom's callback is exempt because it is authenticated by
		// the secret path and IP allowlist instead.
		if ctx.Request.Method == http.MethodPost &&
			!strings.HasPrefix(ctx.Request.URL.Path, "/mpesa/callback") &&
			!sameOrigin(ctx.Request) {
			ctx.Output.SetStatus(http.StatusForbidden)
			ctx.WriteString("Blocked: this request did not come from our site. Go back, reload the page and try again.")
			// Writing a response does NOT stop Beego from running the matched
			// controller — so /register would still insert the user, /pay would
			// still call STKPush, etc. Panic with ErrAbort to unwind the request
			// before any handler method runs. This is the same mechanism
			// Controller.StopRun() uses, and requires RecoverPanic to be on
			// (which it must be already, or every c.go_() would log a panic).
			panic(web.ErrAbort)
		}
	})
	web.ErrorHandler("403", func(w http.ResponseWriter, r *http.Request) {
		errPage(w, 403, "Not allowed", "You do not have access to this page.")
	})
	web.ErrorHandler("404", func(w http.ResponseWriter, r *http.Request) {
		errPage(w, 404, "Page not found", "That page does not exist or has moved.")
	})
	web.ErrorHandler("500", func(w http.ResponseWriter, r *http.Request) {
		errPage(w, 500, "Something went wrong", "We have logged the problem. Please try again in a moment.")
	})
}

func sameOrigin(r *http.Request) bool {
	host := r.Host
	if trustedProxy() {
		if h := r.Header.Get("X-Forwarded-Host"); h != "" {
			host = h
		}
	}
	for _, name := range []string{"Origin", "Referer"} {
		if v := r.Header.Get(name); v != "" {
			u, err := url.Parse(v)
			return err == nil && strings.EqualFold(u.Host, host)
		}
	}
	return false
}

func errPage(w http.ResponseWriter, code int, title, msg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	t, m := html.EscapeString(title), html.EscapeString(msg)
	fmt.Fprintf(w, `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">`+
		`<title>%s</title><link rel="stylesheet" href="/static/css/app.css"></head><body><main><h1>%s</h1><p class="lead">%s</p>`+
		`<p><a class="btn" href="/">Back to AeroPrep</a></p></main></body></html>`, t, t, m)
}

// ---------- rate limiting (in memory; fine for a single server) ----------

var lim = struct {
	sync.Mutex
	hits map[string][]time.Time
}{hits: map[string][]time.Time{}}

// rateWindow is the longest any bucket retains entries. The background sweeper
// drops anything older, so the map cannot grow without bound and cannot be reset
// wholesale by an attacker who fills it with junk keys.
const rateWindow = time.Hour

// prunedLocked drops entries older than window and returns what is left.
// The caller must hold lim.Lock().
func prunedLocked(key string, window time.Duration) []time.Time {
	cut := time.Now().Add(-window)
	var keep []time.Time
	for _, t := range lim.hits[key] {
		if t.After(cut) {
			keep = append(keep, t)
		}
	}
	if len(keep) == 0 {
		delete(lim.hits, key)
	} else {
		lim.hits[key] = keep
	}
	return keep
}

func blocked(key string, max int, window time.Duration) bool {
	lim.Lock()
	defer lim.Unlock()
	return len(prunedLocked(key, window)) >= max
}

func record(key string) {
	lim.Lock()
	defer lim.Unlock()
	lim.hits[key] = append(lim.hits[key], time.Now())
}

// hit reports whether the limit is already used up; if not, it records this
// attempt atomically so two racing requests cannot both slip under the limit.
func hit(key string, max int, window time.Duration) bool {
	lim.Lock()
	defer lim.Unlock()
	if len(prunedLocked(key, window)) >= max {
		return true
	}
	lim.hits[key] = append(lim.hits[key], time.Now())
	return false
}

func init() {
	go func() {
		t := time.NewTicker(5 * time.Minute)
		for range t.C {
			lim.Lock()
			cut := time.Now().Add(-rateWindow)
			for k, v := range lim.hits {
				var keep []time.Time
				for _, ts := range v {
					if ts.After(cut) {
						keep = append(keep, ts)
					}
				}
				if len(keep) == 0 {
					delete(lim.hits, k)
				} else {
					lim.hits[k] = keep
				}
			}
			lim.Unlock()
		}
	}()
}

func loginBlocked(ip, email string) bool {
	return blocked("login-ip:"+ip, 30, 15*time.Minute) || blocked("login-em:"+email, 8, 15*time.Minute)
}
func loginFailed(ip, email string) { record("login-ip:" + ip); record("login-em:" + email) }
func loginOK(email string) {
	lim.Lock()
	delete(lim.hits, "login-em:"+email)
	lim.Unlock()
}

// dummyHash makes a login for an unknown email take as long as a real one.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("not-a-real-password"), bcrypt.DefaultCost)

func validEmail(e string) bool {
	if len(e) > 120 || strings.ContainsAny(e, "\r\n <>,;\"") {
		return false
	}
	a, err := mail.ParseAddress(e)
	return err == nil && a.Address == e
}

// ---------- email ----------

func sendMail(to, subject, body string) error {
	if strings.ContainsAny(to+subject, "\r\n") {
		return fmt.Errorf("bad email header")
	}
	host := cfg("smtphost", "")
	if host == "" { // no mail server set up yet: print the message so you can test
		log.Printf("EMAIL (SMTP not configured) to %s\nSubject: %s\n%s", to, subject, body)
		return nil
	}
	user, pass, port := cfg("smtpuser", ""), cfg("smtppass", ""), cfg("smtpport", "587")
	from := cfg("smtpfrom", user)
	// Normalise CRLF so the body cannot accidentally close a header block.
	body = strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\n", "\r\n")
	msg := "From: AeroPrep <" + from + ">\r\nTo: " + to + "\r\nSubject: " + subject +
		"\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n" + body
	return smtp.SendMail(host+":"+port, smtp.PlainAuth("", user, pass, host), from, []string{to}, []byte(msg))
}

func mailAsync(to, subject, body string) {
	go func() {
		if err := sendMail(to, subject, body); err != nil {
			log.Printf("email to %s failed: %v", to, err)
		}
	}()
}

// ---------- one-time tokens (email confirmation and password reset) ----------

func newToken(uid int, kind string, ttl time.Duration) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(b)
	sum := sha256.Sum256([]byte(tok))
	if _, err := orm.NewOrm().Insert(&models.Token{
		UserId:  uid,
		Kind:    kind,
		Hash:    hex.EncodeToString(sum[:]),
		Expires: time.Now().Add(ttl),
	}); err != nil {
		return "", err
	}
	return tok, nil
}

// useToken marks the token as used atomically so two racing requests cannot both
// succeed. Returns the user id the token belonged to.
func useToken(tok, kind string) (int, bool) {
	sum := sha256.Sum256([]byte(tok))
	h := hex.EncodeToString(sum[:])
	o := orm.NewOrm()
	n, err := o.QueryTable("token").
		Filter("hash", h).
		Filter("kind", kind).
		Filter("used", false).
		Filter("expires__gt", time.Now()).
		Update(orm.Params{"used": true})
	if err != nil || n == 0 {
		return 0, false
	}
	t := &models.Token{}
	if o.QueryTable("token").Filter("hash", h).One(t) != nil {
		return 0, false
	}
	return t.UserId, true
}

func sendVerify(u *models.User) {
	tok, err := newToken(u.Id, "verify", 48*time.Hour)
	if err != nil {
		log.Printf("new verify token for user %d: %v", u.Id, err)
		return
	}
	mailAsync(u.Email, "Confirm your email for AeroPrep",
		fmt.Sprintf("Hello %s,\n\nPlease confirm your email address:\n%s/verify/%s\n\nThe link works for 48 hours. If you did not create an account, ignore this message.\n", u.Name, siteURL(), tok))
}

func userVerified(uid int) bool {
	u := &models.User{Id: uid}
	return uid != 0 && orm.NewOrm().Read(u) == nil && u.Verified
}

// ---------- account pages: forgot password, reset, confirm email ----------

type Acct struct{ Base }

func (c *Acct) ForgotForm() { c.TplName = "forgot.tpl" }

func (c *Acct) Forgot() {
	ip := clientIP(c.Ctx.Request)
	if hit("forgot:"+ip, 5, time.Hour) {
		c.go_("/forgot", "Too many requests. Please try again in an hour.")
	}
	email := strings.ToLower(strings.TrimSpace(c.GetString("email")))
	// Do the lookup, token creation and mail off the request goroutine so the
	// response time does not reveal whether the email is registered.
	if validEmail(email) {
		go func() {
			u := &models.User{Email: email}
			if orm.NewOrm().Read(u, "Email") != nil {
				return
			}
			tok, err := newToken(u.Id, "reset", time.Hour)
			if err != nil {
				log.Printf("new reset token for user %d: %v", u.Id, err)
				return
			}
			mailAsync(u.Email, "Reset your AeroPrep password",
				fmt.Sprintf("Hello %s,\n\nUse this link to choose a new password (valid for 1 hour):\n%s/reset/%s\n\nIf you did not ask for this, ignore this message.\n", u.Name, siteURL(), tok))
		}()
	}
	// the same answer whether or not the email exists
	c.go_("/login", "If that email is registered, a reset link is on its way. Check your inbox and spam folder.")
}

func (c *Acct) ResetForm() {
	c.Data["Token"] = c.Ctx.Input.Param(":token")
	c.TplName = "reset.tpl"
}

func (c *Acct) Reset() {
	tok := c.Ctx.Input.Param(":token")
	pw := c.GetString("password")
	if len(pw) < 8 || len(pw) > 72 {
		c.go_("/reset/"+tok, "Choose a password of 8 to 72 characters.")
	}
	uid, ok := useToken(tok, "reset")
	if !ok {
		c.go_("/forgot", "That reset link is invalid or has expired. Request a new one.")
	}
	h, _ := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	orm.NewOrm().Update(&models.User{Id: uid, Password: string(h), Verified: true}, "Password", "Verified")
	c.go_("/login", "Password changed. You can log in now.")
}

func (c *Acct) Verify() {
	if uid, ok := useToken(c.Ctx.Input.Param(":token"), "verify"); ok {
		orm.NewOrm().Update(&models.User{Id: uid, Verified: true}, "Verified")
		c.go_("/", "Email confirmed. Thank you.")
	}
	c.go_("/", "That confirmation link is invalid or has expired. Log in and ask for a new one.")
}

func (c *Acct) ResendVerify() {
	c.need()
	u := &models.User{Id: c.uid()}
	if orm.NewOrm().Read(u) != nil || u.Verified {
		c.go_("/", "")
	}
	if hit(fmt.Sprintf("resend:%d", u.Id), 3, time.Hour) {
		c.go_("/", "Please wait before asking for another email.")
	}
	sendVerify(u)
	c.go_("/", "We sent a new confirmation link to "+u.Email+".")
}

// ---------- legal pages ----------

type Legal struct{ Base }

func (c *Legal) Terms()   { c.TplName = "terms.tpl" }
func (c *Legal) Privacy() { c.TplName = "privacy.tpl" }
func (c *Legal) Refunds() { c.TplName = "refunds.tpl" }

// ---------- M-Pesa callback ----------

type PayHook struct{ web.Controller }

// trusted: in live mode the URL must carry the secret from app.conf, and, if
// mpesaips is set, come from one of those addresses.
func (c *PayHook) trusted() bool {
	if !payments.Live() {
		return true
	}
	secret := cfg("mpesasecret", "")
	if secret == "" || subtle.ConstantTimeCompare([]byte(c.Ctx.Input.Param(":secret")), []byte(secret)) != 1 {
		return false
	}
	ip := clientIP(c.Ctx.Request)
	if ips := cfg("mpesaips", ""); ips != "" {
		for _, s := range strings.Split(ips, ",") {
			if strings.TrimSpace(s) == ip {
				return true
			}
		}
		log.Printf("M-Pesa callback from an address not in mpesaips: %s", ip)
		return false
	}
	log.Printf("M-Pesa callback accepted with secret but mpesaips is not set; consider setting it. ip=%s", ip)
	return true
}

func (c *PayHook) Post() {
	if !c.trusted() {
		c.Ctx.Output.SetStatus(404)
		return
	}
	var cb struct {
		Body struct {
			StkCallback struct {
				CheckoutRequestID string
				ResultCode        int
				CallbackMetadata  struct {
					Item []struct {
						Name  string
						Value interface{}
					}
				}
			} `json:"stkCallback"`
		}
	}
	if err := json.Unmarshal(c.Ctx.Input.RequestBody, &cb); err != nil {
		log.Printf("M-Pesa callback: bad json: %v", err)
		c.Data["json"] = map[string]any{"ResultCode": 0, "ResultDesc": "Accepted"}
		c.ServeJSON()
		return
	}
	s := cb.Body.StkCallback
	o := orm.NewOrm()
	p := &models.Payment{}
	if s.CheckoutRequestID != "" &&
		o.QueryTable("payment").
			Filter("checkout_id", s.CheckoutRequestID).
			Filter("status", "pending").
			One(p) == nil {
		p.Status = "failed"
		if s.ResultCode == 0 {
			var amount float64
			for _, it := range s.CallbackMetadata.Item {
				switch it.Name {
				case "Amount":
					switch v := it.Value.(type) {
					case float64:
						amount = v
					case string:
						if f, err := strconv.ParseFloat(v, 64); err == nil {
							amount = f
						}
					}
				case "MpesaReceiptNumber":
					if v, ok := it.Value.(string); ok && len(v) <= 64 {
						p.Receipt = v
					}
				}
			}
			// Compare with a small tolerance so 100.000001 still matches but
			// 100.99 does not.
			if math.Abs(amount-float64(p.Amount)) < 0.01 {
				p.Status = "paid"
			} else {
				p.Status = "mismatch"
				log.Printf("M-Pesa amount mismatch on payment %d: paid %v, expected %d, receipt %s", p.Id, amount, p.Amount, p.Receipt)
			}
		}
		o.Update(p, "Status", "Receipt")
	}
	c.Data["json"] = map[string]any{"ResultCode": 0, "ResultDesc": "Accepted"}
	c.ServeJSON()
}
