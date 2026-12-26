package models

import "github.com/beego/beego/v2/client/orm"

// TopicTrial counts free attempts. Topic "" is the full test.
type TopicTrial struct {
	Id       int
	UserId   int
	ModuleId int
	Topic    string `orm:"size(20)"`
	Used     int
}

type Mistake struct {
	Id         int
	UserId     int
	ModuleId   int
	QuestionId int
	Hits       int // correct answers since the last miss
}

type ActiveLogin struct {
	Id     int
	UserId int `orm:"unique"`
	Stamp  string
}

func (*Mistake) TableUnique() [][]string    { return [][]string{{"UserId", "QuestionId"}} }
func (*TopicTrial) TableUnique() [][]string { return [][]string{{"UserId", "ModuleId", "Topic"}} }
func init()                                 { orm.RegisterModel(new(TopicTrial), new(Mistake), new(ActiveLogin)) }
