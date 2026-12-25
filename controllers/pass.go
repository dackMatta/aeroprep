package controllers

import (
	"strconv"
	"time"

	"aeroprep/models"
	"aeroprep/payments"

	"github.com/beego/beego/v2/client/orm"
	"github.com/beego/beego/v2/server/web"
)

type Pass struct{ Base }

func passPrice() int {
	if n, err := strconv.Atoi(cfg("passprice", "500")); err == nil && n > 0 {
		return n
	}
	return 500
}

func (c *Pass) Get() {
	c.need()
	until, ok := models.PassUntil(c.uid())
	c.Data["Active"], c.Data["Until"] = ok, until.Format("2 Jan 2006")
	c.Data["Price"], c.Data["Days"] = passPrice(), models.PassDays()
	c.TplName = "pass.tpl"
}

func (c *Pass) Post() {
	c.need()
	u := c.uid()
	if _, ok := models.PassUntil(u); ok {
		c.go_("/pass", "Your pass is already active.")
	}
	if web.BConfig.RunMode == "prod" && !payments.Live() {
		c.go_("/pass", "Payments are not open yet.")
	}
	if !userVerified(u) {
		c.go_("/pass", "Please confirm your email before paying.")
	}
	if hit("pay:"+strconv.Itoa(u), 5, 30*time.Minute) {
		c.go_("/pass", "Too many payment attempts. Please wait a few minutes.")
	}
	phone, err := payments.NormalizePhone(c.GetString("phone"))
	if err != nil {
		c.go_("/pass", err.Error())
	}
	o := orm.NewOrm()
	p := &models.Payment{UserId: u, ModuleId: 0, Phone: phone, Amount: passPrice(), Status: "pending"}
	if _, err := o.Insert(p); err != nil {
		c.go_("/pass", "Could not start the payment. Try again.")
	}
	cid, err := payments.STKPush(phone, p.Amount, "PASS"+strconv.Itoa(p.Id))
	if err != nil {
		p.Status = "failed"
		o.Update(p, "Status")
		c.go_("/pass", err.Error())
	}
	p.CheckoutId = cid
	msg := "Check your phone and enter your M-Pesa PIN, then refresh this page."
	if !payments.Live() {
		p.Status, msg = "paid", "Test mode: your pass is active."
	}
	o.Update(p, "CheckoutId", "Status")
	c.go_("/pass", msg)
}
