package controllers

import (
	"aeroprep/models"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/beego/beego/v2/client/orm"
	"github.com/beego/beego/v2/server/web"
)

const passMark = 75
const secPerQuestion = 75 // exam time allowed per question

func Routes() {
	web.Router("/", &Home{})
	web.Router("/report", &Rep{}, "post:Create")
	web.Router("/admin/reports", &Adm{}, "get:List")
	web.Router("/admin/reports/resolve", &Adm{}, "post:Resolve")
	web.Router("/module/:id", &ModuleCtl{})
	web.Router("/test/:id", &Test{}, "get:Show;post:Answer")
	web.Router("/test/:id/next", &Test{}, "post:Next")
	web.Router("/pay/:id", &Pay{})
	web.Router("/mpesa/callback/:secret", &PayHook{})
	web.Router("/forgot", &Acct{}, "get:ForgotForm;post:Forgot")
	web.Router("/reset/:token", &Acct{}, "get:ResetForm;post:Reset")
	web.Router("/verify/resend", &Acct{}, "post:ResendVerify")
	web.Router("/verify/:token", &Acct{}, "get:Verify")
	web.Router("/terms", &Legal{}, "get:Terms")
	web.Router("/privacy", &Legal{}, "get:Privacy")
	web.Router("/refunds", &Legal{}, "get:Refunds")
	web.Router("/ref/:id", &Ref{})
	web.Router("/login", &Auth{}, "get:LoginForm;post:Login")
	web.Router("/register", &Auth{}, "get:RegisterForm;post:Register")
	web.Router("/logout", &Auth{}, "get:Logout")
	web.Router("/test/:id/finish", &Test{}, "post:Submit")
	web.Router("/pass", &Pass{})
	web.Router("/admin/q", &AdmQ{}, "get:List")
	web.Router("/admin/q/:id", &AdmQ{}, "get:Edit;post:Save")
}

// ---------- shared base ----------

var (
	adminEmailOnce sync.Once
	adminEmailVal  string
)

func adminEmail() string {
	adminEmailOnce.Do(func() {
		em := os.Getenv("ADMIN_EMAIL")
		if em == "" {
			em, _ = web.AppConfig.String("adminemail")
		}
		adminEmailVal = strings.ToLower(strings.TrimSpace(em))
	})
	return adminEmailVal
}

type Base struct {
	web.Controller
	db    orm.Ormer
	admin bool
}

func (c *Base) Prepare() {
	c.db = orm.NewOrm()
	c.singleLogin()
	c.Layout = "layout.tpl"
	uid := c.uid()
	c.Data["Uid"] = uid
	c.Data["Name"], _ = c.GetSession("name").(string)
	if f := c.GetSession("flash"); f != nil {
		c.Data["Flash"] = f
		c.DelSession("flash")
	}
	verified := true
	if uid != 0 {
		verified = userVerified(uid)
	}
	c.Data["Verified"] = verified
	c.admin = isAdmin(c.db, uid)
	c.Data["Admin"] = c.admin
}

func (c *Base) uid() int { id, _ := c.GetSession("uid").(int); return id }

func (c *Base) go_(url, msg string) {
	if msg != "" {
		c.SetSession("flash", msg)
	}
	c.Redirect(url, 302)
	c.StopRun()
}

func (c *Base) need() {
	if c.uid() == 0 {
		c.go_("/login", "Log in to continue.")
	}
}

func (c *Base) module() *models.Module {
	id, _ := strconv.Atoi(c.Ctx.Input.Param(":id"))
	m := &models.Module{Id: id}
	if c.db.Read(m) != nil {
		c.Abort("404")
	}
	return m
}
