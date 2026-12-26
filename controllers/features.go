package controllers

import (
	"crypto/rand"
	"encoding/hex"
	"strconv"

	"aeroprep/models"
)

var freeModules = map[string]bool{"M1": true, "M2": true, "M3": true}

// gate stops a second test on a paid module that is not unlocked.
const (
	freeFull = 1 // free full tests per paid module
	freeSub  = 3 // free attempts per sub-module
)

func freeLimit(topic string) int {
	if topic == "" {
		return freeFull
	}
	return freeSub
}

// gate uses up one free attempt, or stops the user when none are left.
func (c *Test) gate(m *models.Module, topic string) {
	u := c.uid()
	if freeModules[m.Code] || models.HasAccess(u, m.Id) {
		return
	}
	back := "/module/" + strconv.Itoa(m.Id)
	if topic == "mistakes" {
		c.go_(back, "Unlock this module to practise your mistakes.")
	}
	c.db.Insert(&models.TopicTrial{UserId: u, ModuleId: m.Id, Topic: topic}) // fails harmlessly if it exists
	res, err := c.db.Raw("UPDATE topic_trial SET used = used + 1 WHERE user_id = ? AND module_id = ? AND topic = ? AND used < ?",
		u, m.Id, topic, freeLimit(topic)).Exec()
	if err == nil {
		if n, _ := res.RowsAffected(); n == 1 {
			return
		}
	}
	c.go_(back, "You have used your free attempts here. Unlock the module to continue.")
}

// access fills the module page.
func (c *Base) access(m *models.Module) {
	u := c.uid()
	unlocked := freeModules[m.Code] || (u != 0 && models.HasAccess(u, m.Id))
	left := map[string]int{"": freeFull}
	for _, t := range topicList[m.Code] {
		left[t.Key] = freeSub
	}
	var used []*models.TopicTrial
	c.db.QueryTable("topic_trial").Filter("user_id", u).Filter("module_id", m.Id).Limit(-1).All(&used)
	for _, t := range used {
		left[t.Topic] = freeLimit(t.Topic) - t.Used
	}
	c.Data["Free"], c.Data["Unlocked"], c.Data["Left"] = freeModules[m.Code], unlocked, left
	n, _ := c.db.QueryTable("mistake").Filter("user_id", u).Filter("module_id", m.Id).Count()
	c.Data["Mistakes"] = n
}

// mark records a miss, or counts a correct answer; two correct answers clear it.
func (c *Test) mark(mid, qid int, right bool) {
	u := c.uid()
	x := &models.Mistake{}
	found := c.db.QueryTable("mistake").Filter("user_id", u).Filter("question_id", qid).One(x) == nil
	switch {
	case !right && !found:
		c.db.Insert(&models.Mistake{UserId: u, ModuleId: mid, QuestionId: qid})
	case !right:
		x.Hits = 0
		c.db.Update(x, "Hits")
	case found && x.Hits >= 1:
		c.db.Delete(x)
	case found:
		x.Hits++
		c.db.Update(x, "Hits")
	}
}

func (c *Test) markExam(r *Run, mid int) {
	var qs []*models.Question
	c.db.QueryTable("question").Filter("id__in", r.IDs).All(&qs, "Id", "Answer")
	ans := map[int]int{}
	for _, q := range qs {
		ans[q.Id] = q.Answer
	}
	for i, id := range r.IDs {
		if r.Picks[i] >= 0 { // blanks are not recorded
			c.mark(mid, id, r.Picks[i] == ans[id])
		}
	}
}

func (c *Test) mistakeIDs(mid int) []int {
	var xs []*models.Mistake
	c.db.QueryTable("mistake").Filter("user_id", c.uid()).Filter("module_id", mid).OrderBy("Hits", "Id").Limit(50).All(&xs)
	ids := []int{}
	for _, x := range xs {
		ids = append(ids, x.QuestionId)
	}
	return ids
}

// ---------- one active login per account ----------

func (c *Base) newLogin(uid int) {
	b := make([]byte, 16)
	rand.Read(b)
	stamp := hex.EncodeToString(b)
	l := &models.ActiveLogin{UserId: uid}
	if c.db.Read(l, "UserId") == nil {
		l.Stamp = stamp
		c.db.Update(l, "Stamp")
	} else {
		l.Stamp = stamp
		c.db.Insert(l)
	}
	c.SetSession("stamp", stamp)
}

func (c *Base) singleLogin() {
	u := c.uid()
	if u == 0 {
		return
	}
	stamp, _ := c.GetSession("stamp").(string)
	l := &models.ActiveLogin{UserId: u}
	if stamp != "" && c.db.Read(l, "UserId") == nil && l.Stamp == stamp {
		return
	}
	c.DelSession("uid")
	c.DelSession("name")
	c.DelSession("run")
	c.go_("/login", "You were logged out because this account signed in somewhere else.")
}
