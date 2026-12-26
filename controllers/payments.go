package controllers

import (
	"aeroprep/models"
	"aeroprep/payments"
	"encoding/json"
	"strconv"
	"time"

	"github.com/beego/beego/v2/client/orm"
	"github.com/beego/beego/v2/server/web"
)

// ---------- payment ----------

type Pay struct{ Base }

func (c *Pay) Post() {
	c.need()
	m := c.module()
	u := c.uid()
	back := "/module/" + strconv.Itoa(m.Id)
	if !userVerified(u) {
		c.go_(back, "Please confirm your email before paying. We sent you a link when you registered.")
	}
	if freeModules[m.Code] || models.HasAccess(u, m.Id) {
		c.go_(back, "")
	}
	if web.BConfig.RunMode == "prod" && !payments.Live() {
		c.go_(back, "Payments are not open yet.")
	}
	if hit("pay:"+strconv.Itoa(u), 5, 30*time.Minute) {
		c.go_(back, "Too many payment attempts. Please wait a few minutes.")
	}
	phone, err := payments.NormalizePhone(c.GetString("phone"))
	if err != nil {
		c.go_(back, err.Error())
	}
	o := c.db
	p := &models.Payment{UserId: u, ModuleId: m.Id, Phone: phone, Amount: m.Price, Status: "pending"}
	o.Insert(p)
	cid, err := payments.STKPush(phone, m.Price, "AP"+strconv.Itoa(p.Id))
	if err != nil {
		p.Status = "failed"
		o.Update(p, "Status")
		c.go_(back, err.Error())
	}
	p.CheckoutId = cid
	msg := "Check your phone, enter your M-Pesa PIN, then refresh this page."
	if !payments.Live() {
		p.Status, msg = "paid", "Test mode: payment simulated and notes unlocked."
	}
	o.Update(p, "CheckoutId", "Status")
	c.go_(back, msg)
}

// Callback is called by Safaricom when the customer approves or cancels.
type Callback struct{ web.Controller }

func (c *Callback) Post() {
	var cb struct {
		Body struct {
			StkCallback struct {
				CheckoutRequestID string
				ResultCode        int
			} `json:"stkCallback"`
		}
	}
	json.Unmarshal(c.Ctx.Input.RequestBody, &cb)
	s := cb.Body.StkCallback
	status := "failed"
	if s.ResultCode == 0 {
		status = "paid"
	}
	orm.NewOrm().QueryTable("payment").
		Filter("checkout_id", s.CheckoutRequestID).
		Filter("status", "pending").
		Update(orm.Params{"status": status})
	c.Data["json"] = map[string]any{"ResultCode": 0, "ResultDesc": "Accepted"}
	c.ServeJSON()
}
