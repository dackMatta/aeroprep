package controllers

import (
	"aeroprep/models"
	"encoding/gob"
	"encoding/json"
	"log"
	"math"
	"math/rand"
	"sort"
	"strconv"
	"time"
)

// Topic is a sub-module of a module (a group of questions).

type Topic struct {
	Key, Label  string
	Count, Take int
}

func topicLabel(code, key string) string {
	if key == "mistakes" {
		return "My mistakes"
	}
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
	if topic == "mistakes" {
		ids := c.mistakeIDs(m.Id)
		if len(ids) == 0 {
			c.go_("/module/"+strconv.Itoa(m.Id), "No mistakes to practise. Well done.")
		}
		q = q.Filter("id__in", ids)
	} else if topic != "" {
		q = q.Filter("topic", topic)
	}
	q.Limit(-1).All(&qs)
	if len(qs) == 0 {
		c.go_("/module/"+strconv.Itoa(m.Id), "This module has no questions yet.")
	}
	c.gate(m, topic)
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
	c.markExam(r, m.Id)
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
			c.go_("/module/"+strconv.Itoa(m.Id), "")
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
		if r.Topic != "mistakes" {
			c.db.Insert(&models.Attempt{UserId: c.uid(), ModuleId: m.Id, Score: r.Score, Total: len(r.IDs)})
		}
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
	c.mark(m.Id, q.Id, pick == q.Answer)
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
