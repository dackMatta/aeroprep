package main

import (
	"aeroprep/controllers"
	"aeroprep/models"

	"github.com/beego/beego/v2/server/web"
	_ "github.com/beego/beego/v2/server/web/session/mysql"
)

func main() {
	models.Init()
	controllers.Routes()
	controllers.SecurityFilters()
	web.Run()
}
