package main

import (
	_ "embed"
	"html/template"
	"log"
	"net/http"
)

//go:embed dashboard.html
var dashboardHTML string

var dashboardTemplate = template.Must(template.New("dashboard").Parse(dashboardHTML))

type dashboardPage struct {
	Assignment string
	Summary    *assignmentSummary
	Error      string
}

func renderDashboard(w http.ResponseWriter, status int, page dashboardPage) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := dashboardTemplate.Execute(w, page); err != nil {
		log.Printf("вывод сводки: %v", err)
	}
}
