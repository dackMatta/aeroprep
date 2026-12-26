package controllers

import (
	"aeroprep/models"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// ---------- auth ----------

type Auth struct{ Base }

func (c *Auth) LoginForm()    { c.Data["Mode"] = "login"; c.TplName = "auth.tpl" }
func (c *Auth) RegisterForm() { c.Data["Mode"] = "register"; c.TplName = "auth.tpl" }

func (c *Auth) sign(u *models.User) {
	c.SessionRegenerateID()
	c.newLogin(u.Id)
	c.SetSession("uid", u.Id)
	c.SetSession("name", u.Name)
	c.go_("/", "")
}

func (c *Auth) Login() {
	ip := c.Ctx.Input.IP()
	email := strings.ToLower(strings.TrimSpace(c.GetString("email")))
	pw := c.GetString("password")
	if loginBlocked(ip, email) {
		c.go_("/login", "Too many attempts. Please wait 15 minutes and try again.")
	}
	u := &models.User{Email: email}
	if c.db.Read(u, "Email") != nil {
		bcrypt.CompareHashAndPassword(dummyHash, []byte(pw))
		loginFailed(ip, email)
		c.go_("/login", "Email or password is incorrect.")
	}
	if bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(pw)) != nil {
		loginFailed(ip, email)
		c.go_("/login", "Email or password is incorrect.")
	}
	loginOK(email)
	c.sign(u)
}

func (c *Auth) Register() {
	if hit("reg:"+c.Ctx.Input.IP(), 5, time.Hour) {
		c.go_("/register", "Too many sign-ups from this connection. Please try again later.")
	}
	email := strings.ToLower(strings.TrimSpace(c.GetString("email")))
	name, pw := strings.TrimSpace(c.GetString("name")), c.GetString("password")
	if name == "" || len(name) > 80 || !validEmail(email) || len(pw) < 8 || len(pw) > 72 {
		c.go_("/register", "Enter your name, a valid email and a password of 8 to 72 characters.")
	}
	h, _ := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	u := &models.User{Name: name, Email: email, Password: string(h)}
	if _, err := c.db.Insert(u); err != nil {
		c.go_("/register", "That email is already registered. Log in instead.")
	}
	sendVerify(u)
	c.sign(u)
}

func (c *Auth) Logout() { c.DestroySession(); c.go_("/", "") }
