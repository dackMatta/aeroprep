package controllers

import (
	"aeroprep/models"
	"aeroprep/payments"
	"encoding/gob"
	"encoding/json"
	"github.com/beego/beego/v2/client/orm"
	"github.com/beego/beego/v2/server/web"
	"golang.org/x/crypto/bcrypt"
	"log"
	"math"
	"math/rand"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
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

// ---------- home ----------

type Home struct{ Base }

func (c *Home) Get() {
	var mods []*models.Module
	c.db.QueryTable("module").OrderBy("Id").All(&mods)

	owned := make(map[int]bool)
	best := make(map[int]int)
	if u := c.uid(); u != 0 {
		for _, id := range models.OwnedModules(u) {
			owned[id] = true
		}
		var at []*models.Attempt
		c.db.QueryTable("attempt").Filter("user_id", u).All(&at)
		for _, a := range at {
			if a.Total == 0 {
				continue
			}
			if p := a.Score * 100 / a.Total; p > best[a.ModuleId] {
				best[a.ModuleId] = p
			}
		}
	}

	hasRefs := make(map[int]bool, len(mods))
	for _, mod := range mods {
		hasRefs[mod.Id] = len(refFiles(mod)) > 0
	}

	c.Data["Modules"] = mods
	c.Data["Owned"] = owned
	c.Data["Best"] = best
	c.Data["Refs"] = hasRefs
	c.TplName = "home.tpl"
}

// ---------- module page and PDF references ----------

const refDir = "references"

type RefView struct{ File, Title string }

func refFiles(m *models.Module) []string {
	fs, _ := filepath.Glob(filepath.Join(refDir, m.Code, "*.pdf"))
	if len(fs) == 0 {
		return nil
	}
	names := make([]string, len(fs))
	for i, f := range fs {
		names[i] = filepath.Base(f)
	}
	sort.Strings(names)
	return names
}

func refTitle(name string) string {
	t := strings.ReplaceAll(strings.TrimSuffix(name, filepath.Ext(name)), "_", " ")
	return strings.Join(strings.Fields(t), " ")
}

type ModuleCtl struct{ Base }

func (c *ModuleCtl) Get() {
	m := c.module()
	u := c.uid()
	o := c.db

	n, _ := o.QueryTable("question").Filter("module_id", m.Id).Count()

	files := refFiles(m)
	refs := make([]RefView, len(files))
	for i, f := range files {
		refs[i] = RefView{f, refTitle(f)}
	}

	var tq []*models.Question
	o.QueryTable("question").Filter("module_id", m.Id).All(&tq, "Topic")
	cnt := make(map[string]int, len(tq))
	for _, q := range tq {
		cnt[q.Topic]++
	}
	topics := make([]Topic, 0, len(topicList[m.Code]))
	for _, t := range topicList[m.Code] {
		if t.Count = cnt[t.Key]; t.Count > 0 {
			t.Take = testSize(t.Count)
			topics = append(topics, t)
		}
	}

	c.Data["M"] = m
	c.Data["QCount"] = n
	c.Data["Refs"] = refs
	c.Data["Topics"] = topics
	c.Data["FullCount"] = fullSize(m.Code, int(n))

	if u != 0 {
		c.Data["Owned"] = models.HasAccess(u, m.Id)

		var at []*models.Attempt
		o.QueryTable("attempt").Filter("user_id", u).Filter("module_id", m.Id).OrderBy("-Id").Limit(5).All(&at)
		c.Data["Attempts"] = at

		c.Data["Pending"] = o.QueryTable("payment").Filter("user_id", u).Filter("module_id", m.Id).Filter("status", "pending").Exist()

		var ps []*models.Progress
		o.QueryTable("progress").Filter("user_id", u).Filter("module_id", m.Id).All(&ps)
		saved := make(map[string]*ResumeInfo, len(ps))
		for _, p := range ps {
			r := &Run{}
			if json.Unmarshal([]byte(p.State), r) == nil && !r.Finished {
				saved[p.Topic] = progressOf(r)
			}
		}
		c.Data["Saved"] = saved
	}
	c.TplName = "module.tpl"
}

// Ref streams one PDF inline, only to logged-in users who have paid for the module.
type Ref struct{ Base }

func (c *Ref) Get() {
	c.need()
	m := c.module()
	if !models.HasAccess(c.uid(), m.Id) {
		c.go_("/module/"+strconv.Itoa(m.Id), "Unlock this module to read its references.")
	}
	name := filepath.Base(c.GetString("f"))
	if !strings.HasSuffix(strings.ToLower(name), ".pdf") {
		c.Abort("404")
	}
	path := filepath.Join(refDir, m.Code, name)
	if _, err := os.Stat(path); err != nil {
		c.Abort("404")
	}
	h := c.Ctx.ResponseWriter.Header()
	h.Set("Content-Type", "application/pdf")
	h.Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": name}))
	h.Set("Cache-Control", "private, no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(c.Ctx.ResponseWriter, c.Ctx.Request, path)
	c.StopRun()
}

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
	if models.HasAccess(u, m.Id) || len(refFiles(m)) == 0 {
		c.go_(back, "")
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

// Topic is a sub-module of a module (a group of questions).

type Topic struct {
	Key, Label  string
	Count, Take int
}

func topicLabel(code, key string) string {
	for _, t := range topicList[code] {
		if t.Key == key {
			return t.Label
		}
	}
	return ""
}

// testSize: pools of up to 300 questions are tested in full; bigger pools use a random set of 100.
func testSize(n int) int {
	if n > 300 {
		return 100
	}
	return n
}

// allocate splits total questions over sub-modules in proportion to their weights, never giving a
// sub-module more than it has, and passing any shortfall on to the others.
func allocate(total int, w, avail map[string]int) map[string]int {
	alloc := make(map[string]int, len(avail))
	for k, a := range avail {
		if w[k] > 0 && a > 0 {
			alloc[k] = 0
		}
	}
	remaining := total
	for remaining > 0 {
		act := make([]string, 0, len(alloc))
		sumW := 0
		for k := range alloc {
			if alloc[k] < avail[k] {
				act = append(act, k)
				sumW += w[k]
			}
		}
		if len(act) == 0 {
			break
		}
		sort.Strings(act)
		exact := make(map[string]float64, len(act))
		given := 0
		for _, k := range act {
			e := float64(remaining) * float64(w[k]) / float64(sumW)
			exact[k] = e
			n := int(e)
			if room := avail[k] - alloc[k]; n > room {
				n = room
			}
			alloc[k] += n
			given += n
		}
		remaining -= given
		sort.SliceStable(act, func(i, j int) bool {
			return exact[act[i]]-math.Floor(exact[act[i]]) > exact[act[j]]-math.Floor(exact[act[j]])
		})
		for _, k := range act {
			if remaining <= 0 {
				break
			}
			if alloc[k] < avail[k] {
				alloc[k]++
				remaining--
			}
		}
	}
	return alloc
}

// stratified picks the full-exam questions so every sub-module is represented as its weight says.
func stratified(code string, qs []*models.Question, total int) []*models.Question {
	by := make(map[string][]*models.Question)
	for _, q := range qs {
		by[q.Topic] = append(by[q.Topic], q)
	}
	w := make(map[string]int, len(by))
	avail := make(map[string]int, len(by))
	tw := topicWeight[code]
	for k, v := range by {
		avail[k] = len(v)
		if wt, ok := tw[k]; ok && wt > 0 {
			w[k] = wt
		} else {
			w[k] = 1
		}
	}
	out := make([]*models.Question, 0, total)
	for k, n := range allocate(total, w, avail) {
		out = append(out, by[k][:n]...)
	}
	rand.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

// fullSize is the length of the full test: the exam size, or fewer if the bank is smaller.
func fullSize(code string, n int) int {
	if s, ok := examSize[code]; ok && s < n {
		return s
	}
	return testSize(n)
}

type Miss struct{ Pos, ID, Pick int }

type Run struct {
	Mod                int
	Topic              string
	IDs                []int
	I, Score, Pick     int
	Answered, Finished bool
	Missed             []Miss
	Timed, TimedOut    bool
	Deadline           int64  // unix time the test ends
	Left               int    // seconds left when last saved
	Picks              []int  // exam mode: answer chosen for each question, -1 = none
	Flags              []bool // exam mode: flagged for review
}

// PalItem is one numbered button on the question grid.
type PalItem struct {
	N         int
	State     string
	Flag, Cur bool
}

// progressOf summarises a saved run for the module page.
func progressOf(r *Run) *ResumeInfo {
	done := r.I
	if r.Answered {
		done++
	}
	if r.Timed {
		done = 0
		for _, p := range r.Picks {
			if p >= 0 {
				done++
			}
		}
	}
	return &ResumeInfo{done, len(r.IDs), r.Score}
}

type Review struct {
	Pos int
	QView
}

func init() { gob.Register(&Run{}) }

type QView struct {
	ID            int
	Text, Explain string
	Opts          [4]string
	Pick, Ans     int
}

type Test struct{ Base }
type ResumeInfo struct{ Done, Total, Score int }

func (c *Test) saveRun(r *Run) {
	uid := c.uid()
	if r.Timed && !r.Finished { // remember the time left so the clock pauses while away
		if left := int(r.Deadline - time.Now().Unix()); left < 0 {
			r.Left = 0
		} else {
			r.Left = left
		}
	}
	b, _ := json.Marshal(r)
	p := &models.Progress{}
	o := c.db
	err := o.QueryTable("progress").
		Filter("user_id", uid).
		Filter("module_id", r.Mod).
		Filter("topic", r.Topic).
		One(p)
	if err == nil {
		p.State = string(b)
		o.Update(p, "State")
	} else {
		p.UserId, p.ModuleId, p.Topic, p.State = uid, r.Mod, r.Topic, string(b)
		o.Insert(p)
	}
}

func (c *Test) loadRun(mod int, topic string) *Run {
	p := &models.Progress{}
	if c.db.QueryTable("progress").
		Filter("user_id", c.uid()).
		Filter("module_id", mod).
		Filter("topic", topic).
		One(p) != nil {
		return nil
	}
	r := &Run{}
	if json.Unmarshal([]byte(p.State), r) != nil || r.Finished {
		return nil
	}
	if r.Timed && (len(r.Picks) != len(r.IDs) || len(r.Flags) != len(r.IDs)) {
		return nil // an exam saved before flagging existed cannot be resumed
	}
	if r.Timed { // restart the clock from the time that was left
		r.Deadline = time.Now().Unix() + int64(r.Left)
	}
	return r
}

func (c *Test) clearRun(mod int, topic string) {
	c.db.QueryTable("progress").
		Filter("user_id", c.uid()).
		Filter("module_id", mod).
		Filter("topic", topic).
		Delete()
}

func (c *Test) run(m *models.Module) *Run {
	r, _ := c.GetSession("run").(*Run)
	if r == nil || r.Mod != m.Id {
		return nil
	}
	return r
}

// start begins a test on one sub-module (topic), or on all questions when topic is empty.
func (c *Test) start(m *models.Module, topic string) *Run {
	var qs []*models.Question
	q := c.db.QueryTable("question").Filter("module_id", m.Id)
	if topic != "" {
		q = q.Filter("topic", topic)
	}
	q.All(&qs)
	if len(qs) == 0 {
		c.go_("/module/"+strconv.Itoa(m.Id), "This module has no questions yet.")
	}
	rand.Shuffle(len(qs), func(i, j int) { qs[i], qs[j] = qs[j], qs[i] })
	size := testSize(len(qs))
	if topic == "" { // the full test follows the real exam length and spread
		size = fullSize(m.Code, len(qs))
		if topicWeight[m.Code] != nil && size < len(qs) {
			qs = stratified(m.Code, qs, size)
		}
	}
	if size > len(qs) {
		size = len(qs)
	}
	qs = qs[:size]
	ids := make([]int, len(qs))
	for i, x := range qs {
		ids[i] = x.Id
	}
	r := &Run{Mod: m.Id, Topic: topic, IDs: ids, Pick: -1}
	if topic == "" { // the full test is timed like the real exam
		r.Timed = true
		r.Left = secPerQuestion * len(ids)
		r.Deadline = time.Now().Unix() + int64(r.Left)
		r.Picks = make([]int, len(ids))
		for i := range r.Picks {
			r.Picks[i] = -1
		}
		r.Flags = make([]bool, len(ids))
	}
	c.SetSession("run", r)
	c.saveRun(r)
	return r
}

// expire ends a timed exam whose time has run out and marks it.
func (c *Test) expire(r *Run, m *models.Module) {
	if !r.Timed || r.Finished {
		return
	}
	now := time.Now().Unix()
	if r.Deadline <= 0 { // no clock was recorded: restart it from the time left instead of ending the exam
		if r.Left <= 0 {
			r.Left = secPerQuestion * len(r.IDs)
		}
		r.Deadline = now + int64(r.Left)
		c.SetSession("run", r)
		return
	}
	if now < r.Deadline {
		return
	}
	log.Printf("exam time expired: now=%d deadline=%d left=%d questions=%d", now, r.Deadline, r.Left, len(r.IDs))
	c.finishExam(r, m, true)
}

// scoreExam marks every question from the saved picks. A blank answer counts as wrong.
func (c *Test) scoreExam(r *Run) {
	if len(r.IDs) == 0 {
		r.Score, r.Missed = 0, nil
		return
	}
	var qs []*models.Question
	c.db.QueryTable("question").Filter("id__in", r.IDs).All(&qs, "Id", "Answer")
	ans := make(map[int]int, len(qs))
	for _, q := range qs {
		ans[q.Id] = q.Answer
	}
	r.Score, r.Missed = 0, r.Missed[:0]
	for i, id := range r.IDs {
		if r.Picks[i] >= 0 && r.Picks[i] == ans[id] {
			r.Score++
		} else {
			r.Missed = append(r.Missed, Miss{Pos: i + 1, ID: id, Pick: r.Picks[i]})
		}
	}
}

func (c *Test) finishExam(r *Run, m *models.Module, timedOut bool) {
	c.scoreExam(r)
	r.Finished, r.TimedOut = true, timedOut
	c.db.Insert(&models.Attempt{UserId: c.uid(), ModuleId: m.Id, Score: r.Score, Total: len(r.IDs)})
	c.store(r)
}

// examNav saves the current answer and flag, then moves where the candidate asked.
func (c *Test) examNav(r *Run, m *models.Module) {
	back := "/test/" + strconv.Itoa(m.Id)
	if r.I < 0 || r.I >= len(r.IDs) {
		c.go_(back, "")
	}
	if c.GetString("n") != strconv.Itoa(r.I+1) { // stale page: ignore
		c.go_(back, "")
	}
	nav := c.GetString("nav")
	if nav == "clear" {
		r.Picks[r.I] = -1
	} else if p, err := strconv.Atoi(c.GetString("pick")); err == nil && p >= 0 && p <= 3 {
		r.Picks[r.I] = p
	}
	r.Flags[r.I] = c.GetString("flag") != ""
	switch nav {
	case "next":
		if r.I+1 >= len(r.IDs) {
			c.store(r)
			c.go_(back+"?review=1", "")
		}
		r.I++
	case "prev":
		if r.I > 0 {
			r.I--
		}
	case "review":
		c.store(r)
		c.go_(back+"?review=1", "")
	case "exit":
		c.store(r)
		c.go_("/module/"+strconv.Itoa(m.Id), "")
	default: // a question number from the grid, or "stay"
		if g, err := strconv.Atoi(nav); err == nil && g >= 1 && g <= len(r.IDs) {
			r.I = g - 1
		}
	}
	c.store(r)
	c.go_(back, "")
}

// Submit ends the exam from the review screen.
// (It must not be called Finish: Beego runs a method named Finish after every request.)
func (c *Test) Submit() {
	c.need()
	m := c.module()
	if r := c.run(m); r != nil && r.Timed && !r.Finished {
		c.finishExam(r, m, false)
	}
	c.go_("/test/"+strconv.Itoa(m.Id), "")
}

// Show displays the current question, its feedback, the review screen or the final result.
func (c *Test) Show() {
	c.need()
	m := c.module()
	topic := c.GetString("topic")
	clean := "/test/" + strconv.Itoa(m.Id)
	r := c.run(m)
	switch {
	case c.GetString("new") != "": // restart
		c.start(m, topic)
		c.go_(clean, "")
	case c.GetString("start") != "": // clicked on the module page
		sr := c.loadRun(m.Id, topic)
		if sr == nil {
			c.start(m, topic)
			c.go_(clean, "")
		}
		c.Data["M"], c.Data["Choice"] = m, true
		c.Data["Topic"], c.Data["TopicKey"] = topicLabel(m.Code, topic), topic
		c.Data["Saved"] = progressOf(sr)
		c.TplName = "test.tpl"
		return
	case c.GetString("resume") != "" || r == nil: // continue from the saved place
		if sr := c.loadRun(m.Id, topic); sr != nil {
			c.SetSession("run", sr)
			c.go_(clean, "")
		} else if r == nil || r.Topic != topic {
			c.start(m, topic)
			c.go_(clean, "")
		}
	}
	c.expire(r, m)

	if r.Timed && !r.Finished { // jump from the review screen
		if g, err := strconv.Atoi(c.GetString("go")); err == nil && g >= 1 && g <= len(r.IDs) {
			r.I = g - 1
			c.store(r)
			c.go_(clean, "")
		}
	}

	answered := r.I // questions answered so far
	if r.Answered {
		answered++
	}
	if r.Timed {
		answered = 0
		for _, p := range r.Picks {
			if p >= 0 {
				answered++
			}
		}
	}
	attempted := answered
	if r.Finished {
		attempted = len(r.IDs) // unanswered questions count as wrong
	}
	pct := 0
	if attempted > 0 {
		pct = r.Score * 100 / attempted
	}
	nums := make([]int, len(r.Missed))
	for i, x := range r.Missed {
		nums[i] = x.Pos
	}
	wrong := len(r.Missed)
	if r.Finished && !r.Timed {
		wrong += len(r.IDs) - answered
	}
	left := 0
	if r.Timed && !r.Finished {
		if left = int(r.Deadline - time.Now().Unix()); left < 0 {
			left = 0
		}
	}

	c.Data["M"], c.Data["Score"], c.Data["Total"] = m, r.Score, len(r.IDs)
	c.Data["Wrong"], c.Data["WrongNums"], c.Data["Live"] = wrong, nums, pct
	c.Data["Timed"], c.Data["SecsLeft"], c.Data["TimedOut"] = r.Timed, left, r.TimedOut
	c.Data["AllowedMin"], c.Data["Unanswered"] = secPerQuestion*len(r.IDs)/60, len(r.IDs)-answered
	c.Data["TopicKey"], c.Data["Topic"] = r.Topic, topicLabel(m.Code, r.Topic)
	c.TplName = "test.tpl"

	if r.Finished {
		c.Data["Finished"], c.Data["Pct"], c.Data["Pass"] = true, pct, pct >= passMark
		c.showResult(m, r)
		return
	}

	if r.Timed { // question grid for the exam and the review screen
		pal := make([]PalItem, len(r.IDs))
		flagged := make([]int, 0, len(r.IDs))
		unans := make([]int, 0, len(r.IDs))
		for i := range r.IDs {
			st := "todo"
			if r.Picks[i] >= 0 {
				st = "done"
			} else {
				unans = append(unans, i+1)
			}
			if r.Flags[i] {
				flagged = append(flagged, i+1)
			}
			pal[i] = PalItem{N: i + 1, State: st, Flag: r.Flags[i], Cur: i == r.I}
		}
		c.Data["Palette"], c.Data["FlaggedNums"], c.Data["UnansweredNums"] = pal, flagged, unans
		c.Data["AnsweredCount"] = answered
		if c.GetString("review") != "" {
			c.Data["Review"] = true
			return
		}
	}

	if r.I < 0 || r.I >= len(r.IDs) {
		c.clearRun(m.Id, r.Topic)
		c.go_("/module/"+strconv.Itoa(m.Id), "Session expired. Please start the test again.")
	}
	q := &models.Question{Id: r.IDs[r.I]}
	if c.db.Read(q) != nil {
		c.clearRun(m.Id, r.Topic)
		c.go_("/module/"+strconv.Itoa(m.Id), "A question is missing. Please start the test again.")
	}
	v := QView{ID: q.Id, Text: q.Text, Opts: [4]string{q.A, q.B, q.C, q.D}, Pick: -1, Ans: -1}
	if r.Timed {
		v.Pick = r.Picks[r.I]
		c.Data["Flagged"] = r.Flags[r.I]
	} else if r.Answered {
		v.Pick, v.Ans, v.Explain = r.Pick, q.Answer, q.Explain
	}
	c.Data["Q"], c.Data["N"], c.Data["Answered"] = v, r.I+1, r.Answered
	c.Data["Last"], c.Data["Right"] = r.I+1 == len(r.IDs), r.Answered && r.Pick == q.Answer
}

// showResult builds the topic breakdown (for the full exam) and the review of missed questions.
func (c *Test) showResult(m *models.Module, r *Run) {
	if r.Topic == "" && len(topicList[m.Code]) > 0 {
		bd := make([]TopicScore, 0, len(topicList[m.Code]))
		if len(r.IDs) > 0 {
			wrongID := make(map[int]bool, len(r.Missed))
			for _, x := range r.Missed {
				wrongID[x.ID] = true
			}
			var tq []*models.Question
			c.db.QueryTable("question").Filter("id__in", r.IDs).All(&tq, "Id", "Topic")
			byID := make(map[int]string, len(tq))
			for _, q := range tq {
				byID[q.Id] = q.Topic
			}
			tot := make(map[string]int)
			right := make(map[string]int)
			for _, id := range r.IDs {
				t := byID[id]
				tot[t]++
				if !wrongID[id] {
					right[t]++
				}
			}
			for _, t := range topicList[m.Code] {
				if tot[t.Key] > 0 {
					bd = append(bd, TopicScore{t.Label, right[t.Key], tot[t.Key], right[t.Key] * 100 / tot[t.Key]})
				}
			}
		}
		c.Data["Breakdown"] = bd
	}

	if len(r.Missed) == 0 {
		c.Data["Missed"] = []Review{}
		return
	}
	ids := make([]int, len(r.Missed))
	for i, x := range r.Missed {
		ids[i] = x.ID
	}
	var mq []*models.Question
	c.db.QueryTable("question").Filter("id__in", ids).All(&mq)
	qByID := make(map[int]*models.Question, len(mq))
	for _, q := range mq {
		qByID[q.Id] = q
	}
	rv := make([]Review, 0, len(r.Missed))
	for _, x := range r.Missed {
		q := qByID[x.ID]
		if q == nil {
			continue
		}
		rv = append(rv, Review{x.Pos, QView{
			ID: q.Id, Text: q.Text,
			Opts: [4]string{q.A, q.B, q.C, q.D},
			Pick: x.Pick, Ans: q.Answer, Explain: q.Explain,
		}})
	}
	c.Data["Missed"] = rv
}

// advance moves to the next question, or finishes the test and records the attempt.
func (c *Test) advance(r *Run, m *models.Module) {
	r.I++
	r.Answered, r.Pick = false, -1
	if r.I >= len(r.IDs) {
		r.Finished = true
		c.db.Insert(&models.Attempt{UserId: c.uid(), ModuleId: m.Id, Score: r.Score, Total: len(r.IDs)})
	}
}

// store keeps the run in the session and the database (or clears it when finished).
func (c *Test) store(r *Run) {
	c.SetSession("run", r)
	if r.Finished {
		c.clearRun(r.Mod, r.Topic)
	} else {
		c.saveRun(r)
	}
}

// Answer records the chosen option. In exam mode it moves straight on with no feedback.
func (c *Test) Answer() {
	c.need()
	m := c.module()
	back := "/test/" + strconv.Itoa(m.Id)
	r := c.run(m)
	if r != nil {
		c.expire(r, m)
	}
	if r == nil || r.Finished || r.I < 0 || r.I >= len(r.IDs) {
		c.go_(back, "")
	}
	if r.Timed {
		c.examNav(r, m)
	}
	if r.Answered {
		c.go_(back, "")
	}
	pick, err := strconv.Atoi(c.GetString("pick"))
	if err != nil || pick < 0 || pick > 3 {
		c.go_(back, "Choose an answer first.")
	}
	q := &models.Question{Id: r.IDs[r.I]}
	c.db.Read(q)
	r.Pick, r.Answered = pick, true
	if pick == q.Answer {
		r.Score++
	} else {
		r.Missed = append(r.Missed, Miss{Pos: r.I + 1, ID: q.Id, Pick: pick})
	}
	c.store(r)
	c.go_(back, "")
}

// Next moves on after the feedback screen (practice tests only).
func (c *Test) Next() {
	c.need()
	m := c.module()
	back := "/test/" + strconv.Itoa(m.Id)
	r := c.run(m)
	if r != nil {
		c.expire(r, m)
	}
	if r == nil || r.Finished || !r.Answered {
		c.go_(back, "")
	}
	c.advance(r, m)
	c.store(r)
	c.go_(back, "")
}

// ---------- auth ----------

type Auth struct{ Base }

func (c *Auth) LoginForm()    { c.Data["Mode"] = "login"; c.TplName = "auth.tpl" }
func (c *Auth) RegisterForm() { c.Data["Mode"] = "register"; c.TplName = "auth.tpl" }

func (c *Auth) sign(u *models.User) {
	c.SessionRegenerateID()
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
