package models

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/beego/beego/v2/client/orm"
	"github.com/beego/beego/v2/server/web"
	"github.com/go-sql-driver/mysql"
)

// ---------- tables ----------

type User struct {
	Id       int
	Name     string
	Email    string `orm:"unique"`
	Password string
	Verified bool
}

type Module struct {
	Id      int
	Code    string `orm:"size(10)"`
	Title   string
	Summary string
	Notes   string `orm:"type(text)"`
	Price   int    // KES
}

type Question struct {
	Id         int
	ModuleId   int
	Exam       int
	Topic      string `orm:"size(20)"`
	Text       string `orm:"type(text)"`
	A, B, C, D string
	Answer     int    // 0-3 => A-D
	Explain    string `orm:"type(text)"`
}

type Attempt struct {
	Id       int
	UserId   int
	ModuleId int
	Score    int
	Total    int
	Created  time.Time `orm:"auto_now_add;type(datetime)"`
}

type Payment struct {
	Id         int
	UserId     int
	ModuleId   int
	Phone      string
	Receipt    string
	Amount     int
	Status     string    `orm:"size(12)"` // pending | paid | failed | mismatch
	CheckoutId string    `orm:"index"`
	Created    time.Time `orm:"auto_now_add;type(datetime)"`
}

type Progress struct {
	Id       int
	UserId   int
	ModuleId int
	Topic    string    `orm:"size(20)"`
	State    string    `orm:"type(text)"`
	Updated  time.Time `orm:"auto_now;type(datetime)"`
}

type Report struct {
	Id         int
	QuestionId int `orm:"index"`
	UserId     int
	Reason     string
	Note       string    `orm:"type(text)"`
	Status     string    `orm:"index;size(12)"`
	Created    time.Time `orm:"auto_now_add;type(datetime)"`
}

type Token struct {
	Id      int
	UserId  int `orm:"index"`
	Kind    string
	Hash    string    `orm:"index;size(64)"`
	Expires time.Time `orm:"type(datetime)"`
	Used    bool
}

type ImportMeta struct {
	Id   int
	File string `orm:"unique"`
	Sig  string
}

// Indexes that match the queries the site runs on every page.
func (*Question) TableIndex() [][]string { return [][]string{{"ModuleId", "Topic"}} }
func (*Attempt) TableIndex() [][]string  { return [][]string{{"UserId", "ModuleId"}} }
func (*Progress) TableIndex() [][]string { return [][]string{{"UserId", "ModuleId", "Topic"}} }
func (*Payment) TableIndex() [][]string  { return [][]string{{"UserId", "ModuleId", "Status"}} }

// ---------- database ----------

func conf(key, def string) string {
	if v, _ := web.AppConfig.String(key); v != "" {
		return v
	}
	return def
}

func mysqlDSN() string {
	c := mysql.NewConfig()
	c.User = conf("mysqluser", "root")
	c.Passwd = conf("mysqlpass", "")
	if v := os.Getenv("MYSQL_PASSWORD"); v != "" {
		c.Passwd = v
	}
	c.Net, c.Addr = "tcp", conf("mysqlhost", "127.0.0.1:3306")
	c.DBName = conf("mysqldb", "aeroprep")
	c.ParseTime, c.Loc = true, time.Local
	c.InterpolateParams = true // one round trip per query instead of two
	c.Params = map[string]string{"charset": "utf8mb4"}
	return c.FormatDSN()
}

func must(err error) {
	if err != nil {
		log.Fatalf("database: %v", err)
	}
}

func Init() {
	orm.RegisterModel(new(User), new(Module), new(Question), new(Attempt), new(Payment),
		new(Progress), new(Report), new(Token), new(ImportMeta))
	must(orm.RegisterDataBase("default", "mysql", mysqlDSN()))
	db, err := orm.GetDB("default")
	must(err)
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(25)
	db.SetConnMaxLifetime(3 * time.Minute)
	must(orm.RunSyncdb("default", false, false))
	seed()
	importQuestions()
}

// ---------- queries ----------

func PassDays() int {
	if n, err := strconv.Atoi(conf("passdays", "90")); err == nil && n > 0 {
		return n
	}
	return 90
}

// PassUntil: a paid payment with module_id 0 is an all-access pass.
func PassUntil(uid int) (time.Time, bool) {
	var p Payment
	if orm.NewOrm().QueryTable("payment").Filter("user_id", uid).Filter("module_id", 0).Filter("status", "paid").OrderBy("-Id").Limit(1).One(&p) != nil {
		return time.Time{}, false
	}
	until := p.Created.AddDate(0, 0, PassDays())
	return until, time.Now().Before(until)
}

func HasAccess(uid, mid int) bool {
	if _, ok := PassUntil(uid); ok {
		return true
	}
	return orm.NewOrm().QueryTable("payment").Filter("user_id", uid).Filter("module_id", mid).Filter("status", "paid").Exist()
}

func OwnedModules(uid int) []int {
	o := orm.NewOrm()
	ids := []int{}
	if _, ok := PassUntil(uid); ok {
		var ms []*Module
		o.QueryTable("module").Limit(-1).All(&ms, "Id")
		for _, m := range ms {
			ids = append(ids, m.Id)
		}
		return ids
	}
	var ps []*Payment
	o.QueryTable("payment").Filter("user_id", uid).Filter("status", "paid").Limit(-1).All(&ps, "ModuleId")
	for _, p := range ps {
		ids = append(ids, p.ModuleId)
	}
	return ids
}

// ---------- module list ----------

var modules = []Module{
	{Code: "M1", Title: "Mathematics", Summary: "Arithmetic, algebra, geometry"},
	{Code: "M2", Title: "Physics", Summary: "Matter, mechanics, light, sound"},
	{Code: "M3", Title: "Electrical fundamentals", Summary: "DC and AC theory, circuits, machines"},
	{Code: "M4", Title: "Electronic fundamentals", Summary: "Semiconductors, amplifiers, logic"},
	{Code: "M5", Title: "Digital techniques and electronic instrument systems", Summary: "Data buses, EFIS, fibre optics"},
	{Code: "M6", Title: "Materials and hardware", Summary: "Metals, composites, fasteners, bearings"},
	{Code: "M7", Title: "Maintenance practices", Summary: "Tools, torque, wire locking, inspection"},
	{Code: "M8", Title: "Basic aerodynamics", Summary: "Lift, drag, stability, flight controls"},
	{Code: "M9", Title: "Human factors", Summary: "Error, fatigue, communication, the dirty dozen"},
	{Code: "M10", Title: "Aviation legislation", Summary: "ICAO, Part-M, Part-145, Part-66, Part-147"},
	{Code: "M11", Title: "Turbine aeroplane aerodynamics, structures and systems", Summary: "Airframe and systems for turbine aeroplanes"},
	{Code: "M12", Title: "Helicopter aerodynamics, structures and systems", Summary: "Rotors, transmissions, helicopter systems"},
	{Code: "M13", Title: "Aircraft aerodynamics, structures and systems (B2)", Summary: "Avionics-focused airframe systems"},
	{Code: "M14", Title: "Propulsion (B2)", Summary: "Engine indication and control systems"},
	{Code: "M15", Title: "Gas turbine engine", Summary: "Engine theory, fuel, lubrication, starting"},
	{Code: "M16", Title: "Piston engine", Summary: "Engine theory, ignition, fuel, cooling"},
	{Code: "M17", Title: "Propeller", Summary: "Propeller theory, pitch control, maintenance"},
}

// seed adds any module that is not in the database yet.
func seed() {
	o := orm.NewOrm()
	var have []*Module
	o.QueryTable("module").Limit(-1).All(&have, "Code")
	exists := map[string]bool{}
	for _, m := range have {
		exists[m.Code] = true
	}
	for _, m := range modules {
		if !exists[m.Code] {
			m.Price = 100
			if _, err := o.Insert(&m); err != nil {
				log.Printf("seed %s: %v", m.Code, err)
			}
		}
	}
}

// ---------- question import ----------

type fileQuestion struct {
	Exam    int
	Topic   string
	Text    string
	Opts    []string
	Answer  int
	Explain string
}

func (q fileQuestion) row(mid int) Question {
	var o [4]string
	copy(o[:], q.Opts)
	return Question{ModuleId: mid, Exam: q.Exam, Topic: q.Topic, Text: q.Text,
		A: o[0], B: o[1], C: o[2], D: o[3], Answer: q.Answer, Explain: q.Explain}
}

func importQuestions() {
	if on, _ := web.AppConfig.Bool("importjson"); !on {
		return
	}
	files, _ := filepath.Glob("data/*.json")
	for _, f := range files {
		if err := importFile(f); err != nil {
			log.Printf("import %s: %v", f, err)
		}
	}
}

// importFile loads one data file. Unchanged files are skipped without being read.
func importFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	sig := fmt.Sprintf("%d-%d", info.Size(), info.ModTime().Unix())
	o := orm.NewOrm()
	meta := ImportMeta{File: path}
	hadMeta := o.Read(&meta, "File") == nil
	if hadMeta && meta.Sig == sig {
		return nil
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var d struct {
		Module    string
		Questions []fileQuestion
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		return err
	}
	m := Module{Code: d.Module}
	if err := o.Read(&m, "Code"); err != nil {
		return fmt.Errorf("module %q not found: %w", d.Module, err)
	}

	// read what the database already holds once, then compare in memory
	var have []*Question
	if _, err := o.QueryTable("question").Filter("module_id", m.Id).Limit(-1).All(&have); err != nil {
		return err
	}
	key := func(exam int, text string) string { return strconv.Itoa(exam) + "|" + text }
	old := make(map[string]*Question, len(have))
	for _, q := range have {
		old[key(q.Exam, q.Text)] = q
	}
	var fresh, changed []Question
	for _, fq := range d.Questions {
		n := fq.row(m.Id)
		prev, ok := old[key(n.Exam, n.Text)]
		if !ok {
			fresh = append(fresh, n)
			continue
		}
		n.Id = prev.Id
		if n != *prev {
			changed = append(changed, n)
		}
	}

	tx, err := o.Begin()
	if err != nil {
		return err
	}
	// remove old sample questions (exam 0)
	if _, err := tx.QueryTable("question").Filter("module_id", m.Id).Filter("exam", 0).Delete(); err != nil {
		tx.Rollback()
		return err
	}
	for i := range changed {
		if _, err := tx.Update(&changed[i]); err != nil {
			tx.Rollback()
			return err
		}
	}
	if len(fresh) > 0 {
		if _, err := tx.InsertMulti(500, fresh); err != nil {
			tx.Rollback()
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}

	meta.Sig = sig
	if hadMeta {
		_, err = o.Update(&meta)
	} else {
		_, err = o.Insert(&meta)
	}
	log.Printf("import %s: %d added, %d updated", path, len(fresh), len(changed))
	return err
}
