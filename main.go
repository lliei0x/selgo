package main

import (
	_ "embed"
	"encoding/json"
	"log"

	"selgo/internal/app"
)

//go:embed mygo.json
var projectConfig []byte

func main() {
	var project struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(projectConfig, &project); err != nil {
		log.Fatalf("读取 mygo.json：%v", err)
	}
	if project.Version == "" {
		log.Fatal("mygo.json 缺少版本号")
	}
	if err := app.Run(project.Version); err != nil {
		log.Fatal(err)
	}
}
