package controllers

import (
	"aeroprep/models"
	"strconv"
	"strings"

	"github.com/beego/beego/v2/client/orm"
)

// ---------- score breakdown, reports and admin ----------

type TopicScore struct {
	Label             string
	Right, Total, Pct int
}

func isAdmin(o orm.Ormer, uid int) bool {
	if uid == 0 {
		return false
	}
	em := adminEmail()
	if em == "" {
		return false
	}
	u := &models.User{Id: uid}
	return o.Read(u) == nil && u.Verified && strings.ToLower(u.Email) == em
}

type Rep struct{ Base }

func (c *Rep) Create() {
	c.need()
	back := c.GetString("back")
	if !strings.HasPrefix(back, "/test/") {
		back = "/"
	}
	qid, _ := strconv.Atoi(c.GetString("qid"))
	o := c.db
	if o.Read(&models.Question{Id: qid}) != nil {
		c.go_(back, "")
	}
	if o.QueryTable("report").
		Filter("question_id", qid).
		Filter("user_id", c.uid()).
		Filter("status", "open").
		Exist() {
		c.go_(back, "You have already reported this question. Thank you.")
	}
	reason := c.GetString("reason")
	switch reason {
	case "Wrong answer", "Unclear question", "Typing mistake", "Wrong sub-module":
	default:
		reason = "Other"
	}
	note := []rune(strings.TrimSpace(c.GetString("note")))
	if len(note) > 500 {
		note = note[:500]
	}
	o.Insert(&models.Report{QuestionId: qid, UserId: c.uid(), Reason: reason, Note: string(note), Status: "open"})
	c.go_(back, "Thank you. Your report has been sent.")
}

type RptView struct {
	ID                                               int
	Module, Topic, When, Reason, Note, Text, Explain string
	Opts                                             [4]string
	Ans                                              int
}

type Adm struct{ Base }

func (c *Adm) List() {
	c.need()
	if !c.admin {
		c.Abort("404")
	}
	o := c.db
	var rs []*models.Report
	o.QueryTable("report").Filter("status", "open").OrderBy("-Id").Limit(200).All(&rs)

	qids := make([]int, 0, len(rs))
	for _, r := range rs {
		qids = append(qids, r.QuestionId)
	}
	var qs []*models.Question
	if len(qids) > 0 {
		o.QueryTable("question").Filter("id__in", qids).All(&qs)
	}
	qByID := make(map[int]*models.Question, len(qs))
	mids := make([]int, 0, len(qs))
	for _, q := range qs {
		qByID[q.Id] = q
		mids = append(mids, q.ModuleId)
	}
	var ms []*models.Module
	if len(mids) > 0 {
		o.QueryTable("module").Filter("id__in", mids).All(&ms)
	}
	mByID := make(map[int]*models.Module, len(ms))
	for _, m := range ms {
		mByID[m.Id] = m
	}

	views := make([]RptView, 0, len(rs))
	for _, r := range rs {
		q := qByID[r.QuestionId]
		if q == nil {
			continue
		}
		m := mByID[q.ModuleId]
		code := ""
		if m != nil {
			code = m.Code
		}
		views = append(views, RptView{
			ID: r.Id, Module: code, Topic: q.Topic,
			When: r.Created.Format("2 Jan 15:04"), Reason: r.Reason, Note: r.Note,
			Text: q.Text, Explain: q.Explain,
			Opts: [4]string{q.A, q.B, q.C, q.D}, Ans: q.Answer,
		})
	}
	c.Data["Reports"] = views
	c.TplName = "admin.tpl"
}

func (c *Adm) Resolve() {
	c.need()
	if !c.admin {
		c.Abort("404")
	}
	id, _ := strconv.Atoi(c.GetString("id"))
	c.db.QueryTable("report").Filter("id", id).Update(orm.Params{"status": "resolved"})
	c.go_("/admin/reports", "Marked as resolved.")
}
