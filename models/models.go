package models

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/beego/beego/v2/client/orm"
	"github.com/beego/beego/v2/server/web"
	"github.com/go-sql-driver/mysql"
)

type User struct {
	Verified bool
	Id       int
	Name     string
	Email    string `orm:"unique"`
	Password string
}

type Module struct {
	Id      int
	Code    string
	Title   string
	Summary string
	Notes   string `orm:"type(text)"` // paid revision material; paragraphs separated by a blank line
	Price   int    // KES
}

type Question struct {
	Id         int
	ModuleId   int `orm:"index"`
	Exam       int // 0 = general pool, 1+ = numbered exam
	Topic      string
	Text       string `orm:"type(text)"`
	A, B, C, D string
	Answer     int    // 0-3 => A-D
	Explain    string `orm:"type(text)"`
}

type Attempt struct {
	Id       int
	UserId   int `orm:"index"`
	ModuleId int `orm:"index"`
	Score    int
	Total    int
	Created  time.Time `orm:"auto_now_add;type(datetime)"`
}

type Token struct {
	Id      int
	UserId  int `orm:"index"`
	Kind    string
	Hash    string    `orm:"index"`
	Expires time.Time `orm:"type(datetime)"`
	Used    bool
}

type Payment struct {
	Id       int
	UserId   int `orm:"index"`
	ModuleId int `orm:"index"`
	Phone    string
	Receipt  string

	Amount     int
	Status     string    // pending | paid | failed
	CheckoutId string    `orm:"index"`
	Created    time.Time `orm:"auto_now_add;type(datetime)"`
}

// Progress is a saved, unfinished test for one user, module and sub-module ("" = full test).
type Progress struct {
	Id       int
	UserId   int `orm:"index"`
	ModuleId int `orm:"index"`
	Topic    string
	State    string    `orm:"type(text)"`
	Updated  time.Time `orm:"auto_now;type(datetime)"`
}

// Report is a candidate's note about a problem with a question.
type Report struct {
	Id         int
	QuestionId int `orm:"index"`
	UserId     int
	Reason     string
	Note       string    `orm:"type(text)"`
	Status     string    `orm:"index"` // open | resolved
	Created    time.Time `orm:"auto_now_add;type(datetime)"`
}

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
	c.Params = map[string]string{"charset": "utf8mb4"}
	return c.FormatDSN()
}

func Init() {
	orm.RegisterModel(new(User), new(Module), new(Question), new(Attempt), new(Payment), new(Progress), new(ImportMeta), new(Report), new(Token))
	if err := orm.RegisterDataBase("default", "mysql", mysqlDSN()); err != nil {
		panic(err)
	}
	orm.SetMaxIdleConns("default", 10)
	orm.SetMaxOpenConns("default", 50)
	if err := orm.RunSyncdb("default", false, false); err != nil {
		panic(err)
	}
	seed()
	importQuestions()
}

func HasAccess(uid, mid int) bool {
	return orm.NewOrm().QueryTable("payment").Filter("user_id", uid).Filter("module_id", mid).Filter("status", "paid").Exist()
}

func OwnedModules(uid int) []int {
	var ps []*Payment
	orm.NewOrm().QueryTable("payment").Filter("user_id", uid).Filter("status", "paid").All(&ps)
	ids := []int{}
	for _, p := range ps {
		ids = append(ids, p.ModuleId)
	}
	return ids
}

// ---- Sample content: replace with your own vetted material ----

type seedQ struct {
	Mod  string
	Text string
	Opts [4]string
	Ans  int
}

var modules = []Module{
	{Code: "M1", Title: "Mathematics", Summary: "Arithmetic, algebra, geometry"},
	{Code: "M2", Title: "Physics", Summary: "Matter, mechanics, light, sound"},
	{Code: "M3", Title: "Electrical fundamentals", Summary: "DC and AC theory, circuits, machines"},
	{Code: "M4", Title: "Electronic fundamentals", Summary: "Semiconductors, amplifiers, logic"},
	{Code: "M5", Title: "Digital techniques and electronic instrument systems", Summary: "Data buses, EFIS, fibre optics"},
	{Code: "M6", Title: "Materials and hardware", Summary: "Metals, composites, fasteners, bearings"},
	{Code: "M7", Title: "Maintenance practices", Summary: "Tools, torque, wire locking, inspection"},
	{Code: "M8", Title: "Basic aerodynamics", Summary: "Lift, drag, stability, flight controls", Notes: m8Notes},
	{Code: "M9", Title: "Human factors", Summary: "Error, fatigue, communication, the dirty dozen"},
	{Code: "M10", Title: "Aviation legislation", Summary: "ICAO, Part-M, Part-145, Part-66, Part-147",
		Notes: "ICAO sets international standards and recommended practices through the Annexes to the Chicago Convention. Annex 1 covers personnel licensing, Annex 6 covers operation of aircraft and Annex 8 covers the airworthiness of aircraft. National authorities such as KCAA turn these standards into their own regulations and oversee compliance.\n\nUnder the EASA framework, Part-M covers continuing airworthiness, Part-145 covers the approval of maintenance organisations, Part-66 covers the licensing of certifying staff (categories A, B1, B2 and C) and Part-147 covers approved maintenance training organisations.\n\nCertifying staff sign the certificate of release to service only after maintenance has been carried out to approved data, using the correct tools and parts, and with all required inspections complete. Each Part-66 module examination has a pass mark of 75%."},
	{Code: "M11", Title: "Turbine aeroplane aerodynamics, structures and systems", Summary: "Airframe and systems for turbine aeroplanes"},
	{Code: "M12", Title: "Helicopter aerodynamics, structures and systems", Summary: "Rotors, transmissions, helicopter systems"},
	{Code: "M13", Title: "Aircraft aerodynamics, structures and systems (B2)", Summary: "Avionics-focused airframe systems"},
	{Code: "M14", Title: "Propulsion (B2)", Summary: "Engine indication and control systems"},
	{Code: "M15", Title: "Gas turbine engine", Summary: "Engine theory, fuel, lubrication, starting"},
	{Code: "M16", Title: "Piston engine", Summary: "Engine theory, ignition, fuel, cooling"},
	{Code: "M17", Title: "Propeller", Summary: "Propeller theory, pitch control, maintenance"},
}
var m8Notes = strings.Join([]string{
	"The International Standard Atmosphere (ISA) is the reference used to compare aircraft performance. At mean sea level it assumes a temperature of 15°C, a pressure of 1013.25 hPa and a density of 1.225 kg/m³. Temperature falls at about 6.5°C per 1,000 m (roughly 2°C per 1,000 ft) up to the tropopause at about 11 km (36,090 ft), where it is about −56.5°C and then stays constant. Pressure and density both fall with altitude.",

	"Air flowing over a surface forms a thin boundary layer. It starts laminar (smooth) and becomes turbulent downstream of the transition point. Turbulent flow has more skin friction but stays attached longer, which delays separation. The continuity equation says that in steady flow, speed rises where the cross-section narrows. Bernoulli’s principle says that along a streamline, static pressure plus dynamic pressure (½ρV²) is constant, so where speed increases, static pressure falls. A stagnation point is where the airflow is brought to rest and pressure is highest.",

	"Chord is the straight line from leading edge to trailing edge. Camber is the curvature of the aerofoil. Angle of attack (AoA) is the angle between the chord line and the relative airflow, not the angle to the horizon. Lift acts at right angles to the relative airflow and drag acts parallel to it. Lift = ½ × ρ × V² × S × CL, where ρ is air density, V is true airspeed, S is wing area and CL is the lift coefficient. Doubling speed therefore quadruples lift. Lift rises with AoA until the critical angle, after which the airflow separates, CL falls sharply and the wing stalls. A wing can stall at any airspeed or attitude if the critical AoA is exceeded.",

	"Total drag is parasite drag plus induced drag. Parasite drag includes skin friction, form (pressure) drag and interference drag, and it increases with the square of speed. Induced drag is a by-product of lift: high-pressure air under the wing flows round the wing tip towards the low-pressure side above, forming wing-tip vortices. Induced drag is greatest at low speed and high AoA, and is reduced by a high aspect ratio and by winglets. Total drag is lowest at the speed where parasite and induced drag are equal, which is also the speed for the best lift-to-drag ratio.",

	"Flaps and slats increase CL at low speed by increasing camber or wing area and by re-energising the boundary layer, so stalling speed falls, but drag rises. Spoilers destroy lift and add drag, and are used for roll control and as airbrakes. In ground effect, close to the surface, the wing-tip vortices are restricted, so induced drag falls and the wing becomes more efficient.",

	"An aircraft moves about three axes through its centre of gravity: roll about the longitudinal axis (ailerons), pitch about the lateral axis (elevator) and yaw about the vertical axis (rudder). Static stability is the initial tendency to return to equilibrium after a disturbance; dynamic stability describes how the motion develops over time. Dihedral and sweepback give lateral stability, the fin gives directional stability and the tailplane gives longitudinal stability. Dutch roll is a combined yaw and roll oscillation, and swept-wing aircraft use yaw dampers to control it.",

	"Load factor (n) is lift divided by weight. In a level coordinated turn, n = 1 / cos(bank angle), so a 60° bank gives 2 g, and stalling speed rises by the square root of n. Mach number is true airspeed divided by the local speed of sound, which depends only on air temperature. The critical Mach number is the flight Mach number at which the airflow over some part of the aircraft first reaches Mach 1. Above it, shock waves form, causing wave drag, buffet and a possible loss of control effectiveness (Mach tuck). Sweepback raises the critical Mach number.",
}, "\n\n")

var questions = []seedQ{
	{"M1", "Express 3/4 as a percentage.", [4]string{"75%", "25%", "34%", "43%"}, 0},
	{"M1", "Solve for x: 2x + 6 = 14.", [4]string{"x = 4", "x = 10", "x = 7", "x = 3"}, 0},
	{"M1", "What is the area of a circle of radius 5 cm (π ≈ 3.14)?", [4]string{"31.4 cm²", "78.5 cm²", "15.7 cm²", "25 cm²"}, 1},
	{"M3", "Ohm’s law states that voltage equals…", [4]string{"current × resistance", "current ÷ resistance", "resistance ÷ current", "current + resistance"}, 0},
	{"M3", "The SI unit of capacitance is the…", [4]string{"farad", "henry", "ohm", "weber"}, 0},
	{"M3", "Two 10 Ω resistors in series have a total resistance of…", [4]string{"5 Ω", "10 Ω", "20 Ω", "100 Ω"}, 2},
	{"M10", "Which ICAO Annex deals with the airworthiness of aircraft?", [4]string{"Annex 1", "Annex 6", "Annex 8", "Annex 13"}, 2},
	{"M10", "EASA Part-145 covers…", [4]string{"Approval of maintenance organisations", "Licensing of certifying staff", "Continuing airworthiness management", "Approval of training organisations"}, 0},
	{"M10", "The pass mark for each Part-66 module examination is…", [4]string{"50%", "65%", "75%", "90%"}, 2},
	{"M8", "What is the ISA sea-level temperature?", [4]string{"0°C", "15°C", "20°C", "25°C"}, 1},
	{"M8", "What is the ISA sea-level pressure?", [4]string{"1000 hPa", "1013.25 hPa", "1025.13 hPa", "760 hPa"}, 1},
	{"M8", "According to Bernoulli’s principle, when airspeed increases along a streamline, the static pressure…", [4]string{"increases", "decreases", "stays the same", "becomes equal to dynamic pressure"}, 1},
	{"M8", "Angle of attack is the angle between the…", [4]string{"chord line and the horizon", "chord line and the relative airflow", "wing and the fuselage datum", "flight path and the horizon"}, 1},
	{"M8", "If true airspeed doubles and everything else stays constant, lift is multiplied by…", [4]string{"2", "4", "8", "16"}, 1},
	{"M8", "A wing stalls when…", [4]string{"the critical angle of attack is exceeded", "engine power is reduced", "airspeed falls below Mach 0.5", "the flaps are retracted"}, 0},
	{"M8", "Induced drag is reduced by…", [4]string{"a lower aspect ratio", "a higher aspect ratio", "flying slower at a high angle of attack", "removing winglets"}, 1},
	{"M8", "Rotation about the longitudinal axis is called…", [4]string{"pitch", "roll", "yaw", "spin"}, 1},
	{"M8", "Dihedral primarily improves…", [4]string{"directional stability", "lateral stability", "longitudinal stability", "stall speed"}, 1},
	{"M8", "In a level coordinated 60° banked turn, the load factor is approximately…", [4]string{"1.0 g", "1.5 g", "2.0 g", "3.0 g"}, 2},
	{"M8", "Mach number is the ratio of true airspeed to…", [4]string{"the speed of sound at sea level", "the local speed of sound", "indicated airspeed", "ground speed"}, 1},
	{"M8", "Close to the ground, ground effect causes…", [4]string{"an increase in induced drag", "a decrease in lift", "a decrease in induced drag", "a higher stall speed"}, 2},
}

func seed() {
	o := orm.NewOrm()
	for _, m := range modules {
		cur := Module{Code: m.Code}
		if o.Read(&cur, "Code") != nil {
			m.Price = 100
			o.Insert(&m)
			cur = m
		} else if cur.Notes == "" && m.Notes != "" {
			cur.Notes = m.Notes
			o.Update(&cur, "Notes")
		}
		if n, _ := o.QueryTable("question").Filter("module_id", cur.Id).Count(); n == 0 {
			for _, q := range questions {
				if q.Mod == cur.Code {
					o.Insert(&Question{ModuleId: cur.Id, Text: q.Text, A: q.Opts[0], B: q.Opts[1], C: q.Opts[2], D: q.Opts[3], Answer: q.Ans})
				}
			}
		}
	}
}

// importQuestions loads data/*.json once per module. It replaces the sample questions.
func importQuestions() {
	if on, _ := web.AppConfig.Bool("importjson"); !on {
		return
	}
	files, _ := filepath.Glob("data/*.json")
	o := orm.NewOrm()
	for _, f := range files {
		raw, err := os.ReadFile(f)
		info, err2 := os.Stat(f)
		if err != nil || err2 != nil {
			continue
		}
		sig := fmt.Sprintf("%d-%d", info.Size(), info.ModTime().Unix())
		var d struct {
			Module    string
			Questions []struct {
				Exam    int
				Topic   string
				Text    string
				Opts    []string
				Answer  int
				Explain string
			}
		}
		if err := json.Unmarshal(raw, &d); err != nil {
			log.Printf("import %s: cannot read the file: %v", f, err)
			continue
		}
		m := Module{Code: d.Module}
		if o.Read(&m, "Code") != nil {
			log.Printf("import %s: no module with code %q, skipped", f, d.Module)
			continue
		}
		meta := &ImportMeta{File: f}
		hadMeta := o.Read(meta, "File") == nil
		saveMeta := func() {
			meta.Sig = sig
			if hadMeta {
				o.Update(meta)
			} else {
				o.Insert(meta)
			}
		}

		if o.QueryTable("question").Filter("module_id", m.Id).Filter("exam__gt", 0).Exist() {
			if !hadMeta || meta.Sig != sig { // the file changed: refresh existing questions and add new ones
				added, refreshed := 0, 0
				if tx, err := o.Begin(); err == nil {
					for _, q := range d.Questions {
						qs := tx.QueryTable("question").Filter("module_id", m.Id).Filter("exam", q.Exam).Filter("text", q.Text)
						if qs.Exist() {
							qs.Update(orm.Params{"topic": q.Topic, "answer": q.Answer, "explain": q.Explain})
							refreshed++
							continue
						}
						for len(q.Opts) < 4 {
							q.Opts = append(q.Opts, "")
						}
						tx.Insert(&Question{ModuleId: m.Id, Exam: q.Exam, Topic: q.Topic, Text: q.Text,
							A: q.Opts[0], B: q.Opts[1], C: q.Opts[2], D: q.Opts[3], Answer: q.Answer, Explain: q.Explain})
						added++
					}
					tx.Commit()
				}
				log.Printf("import %s: %d new questions added, %d refreshed", f, added, refreshed)
				saveMeta()
			}
			continue
		}

		o.QueryTable("question").Filter("module_id", m.Id).Delete() // remove sample questions
		batch := make([]Question, 0, len(d.Questions))
		for _, q := range d.Questions {
			for len(q.Opts) < 4 {
				q.Opts = append(q.Opts, "")
			}
			batch = append(batch, Question{ModuleId: m.Id, Exam: q.Exam, Topic: q.Topic, Text: q.Text,
				A: q.Opts[0], B: q.Opts[1], C: q.Opts[2], D: q.Opts[3], Answer: q.Answer, Explain: q.Explain})
		}
		o.InsertMulti(200, batch)
		log.Printf("import %s: %d questions loaded", f, len(batch))
		saveMeta()
	}
}

// ImportMeta remembers which version of each data file has been loaded.
type ImportMeta struct {
	Id   int
	File string `orm:"unique"`
	Sig  string
}
