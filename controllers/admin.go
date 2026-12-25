package controllers

import (
	"strconv"
	"strings"

	"aeroprep/models"

	"github.com/beego/beego/v2/client/orm"
)

type AdmQ struct{ Base }

func (c *AdmQ) guard() {
	c.need()
	if !c.admin {
		c.Abort("404")
	}
}

func (c *AdmQ) load() *models.Question {
	id, _ := strconv.Atoi(c.Ctx.Input.Param(":id"))
	q := &models.Question{Id: id}
	if orm.NewOrm().Read(q) != nil {
		c.Abort("404")
	}
	return q
}

func (c *AdmQ) List() {
	c.guard()
	o := orm.NewOrm()
	code := strings.ToUpper(strings.TrimSpace(c.GetString("m")))
	s := strings.TrimSpace(c.GetString("s"))
	qs := o.QueryTable("question")
	if code != "" {
		m := models.Module{Code: code}
		o.Read(&m, "Code")
		qs = qs.Filter("module_id", m.Id)
	}
	if s != "" {
		qs = qs.Filter("text__icontains", s)
	}
	var rows []*models.Question
	qs.OrderBy("Id").Limit(50).All(&rows)
	c.Data["Rows"], c.Data["M"], c.Data["S"] = rows, code, s
	c.TplName = "admin_questions.tpl"
}

func (c *AdmQ) Edit() {
	c.guard()
	c.Data["Q"] = c.load()
	c.TplName = "admin_edit.tpl"
}

func (c *AdmQ) Save() {
	c.guard()
	q := c.load()
	back := "/admin/q/" + strconv.Itoa(q.Id)
	get := func(k string) string { return strings.TrimSpace(c.GetString(k)) }
	q.Topic, q.Text, q.Explain = get("topic"), get("text"), get("explain")
	q.A, q.B, q.C, q.D = get("a"), get("b"), get("c"), get("d")
	ans, err := strconv.Atoi(get("answer"))
	opts := [4]string{q.A, q.B, q.C, q.D}
	if err != nil || ans < 0 || ans > 3 || opts[ans] == "" || q.Text == "" {
		c.go_(back, "Not saved: the question and the correct option cannot be empty.")
	}
	q.Answer = ans
	if _, err := orm.NewOrm().Update(q); err != nil {
		c.go_(back, "Could not save.")
	}
	c.go_(back, "Saved.")
}
