package controllers

import (
	"aeroprep/models"
	"encoding/json"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/beego/beego/v2/client/orm"
)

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
	c.summary(mods)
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

	var rows []orm.Params
	o.Raw("SELECT topic, COUNT(*) AS n FROM question WHERE module_id = ? GROUP BY topic", m.Id).Values(&rows)
	cnt := map[string]int{}
	for _, r := range rows {
		t, _ := r["topic"].(string)
		s, _ := r["n"].(string)
		cnt[t], _ = strconv.Atoi(s)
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
