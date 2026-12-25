package controllers

import (
	"strconv"

	"aeroprep/models"

	"github.com/beego/beego/v2/client/orm"
)

// summary fills the progress panel. Only full-length exams count towards a pass.
func (c *Home) summary(mods []*models.Module) {
	u := c.uid()
	if u == 0 {
		return
	}
	o := orm.NewOrm()
	var at []*models.Attempt
	o.QueryTable("attempt").Filter("user_id", u).Limit(-1).All(&at)
	code := map[int]string{}
	for _, m := range mods {
		code[m.Id] = m.Code
	}
	best := map[int]int{}
	for _, a := range at {
		if a.Total == 0 || a.Total < examSize[code[a.ModuleId]] {
			continue
		}
		if p, seen := best[a.ModuleId]; !seen || a.Score*100/a.Total > p {
			best[a.ModuleId] = a.Score * 100 / a.Total
		}
	}
	passed, weak, low := 0, "", 101
	for id, p := range best {
		if p >= passMark {
			passed++
		}
		if p < low {
			low, weak = p, code[id]
		}
	}
	c.Data["Passed"], c.Data["Tests"], c.Data["Weak"], c.Data["Low"] = passed, len(at), weak, low

	var pr models.Progress
	if o.QueryTable("progress").Filter("user_id", u).OrderBy("-Updated").Limit(1).One(&pr) == nil {
		c.Data["Continue"] = "/test/" + strconv.Itoa(pr.ModuleId) + "?resume=1&topic=" + pr.Topic
	}
}
