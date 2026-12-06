package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"vyshbuild/internal/wire"
)

type gateway struct {
	storeURL   string
	analyzeURL string
	client     *http.Client
}

type assignmentSummary struct {
	wire.Summary
	Pending      []wire.Submission `json:"pending_submissions"`
	PendingError string            `json:"pending_error,omitempty"`
}

func main() {
	g := gateway{
		storeURL:   wire.Env("STORE_URL", "http://127.0.0.1:8081"),
		analyzeURL: wire.Env("ANALYZE_URL", "http://127.0.0.1:8082"),
		client:     &http.Client{Timeout: 6 * time.Second},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /submissions", g.submit)
	mux.HandleFunc("GET /submissions/{id}", g.submission)
	mux.HandleFunc("POST /submissions/{id}/analyze", g.retry)
	mux.HandleFunc("GET /reports/{id}", g.report)
	mux.HandleFunc("GET /assignments/{assignment}/reports", g.reports)
	mux.HandleFunc("GET /dashboard", g.dashboard)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
	})
	wire.Serve(wire.Env("ADDR", ":8080"), mux)
}

func (g gateway) submit(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, wire.MaxUpload))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			wire.Reject(w, 413, "тело запроса превышает лимит")
		} else {
			wire.Reject(w, 400, "не удалось прочитать тело запроса")
		}
		return
	}
	var submission wire.Submission
	if err := wire.Call(r.Context(), g.client, "POST", g.storeURL+"/submissions",
		r.Header.Get("Content-Type"), bytes.NewReader(body), &submission); err != nil {
		respondUpstream(w, "Store", err)
		return
	}
	g.analyze(w, r, submission, 201)
}

func (g gateway) submission(w http.ResponseWriter, r *http.Request) {
	if submission, ok := g.loadSubmission(w, r); ok {
		wire.JSON(w, 200, submission)
	}
}

func (g gateway) retry(w http.ResponseWriter, r *http.Request) {
	if submission, ok := g.loadSubmission(w, r); ok {
		g.analyze(w, r, submission, 200)
	}
}

func (g gateway) loadSubmission(w http.ResponseWriter, r *http.Request) (wire.Submission, bool) {
	var submission wire.Submission
	id := r.PathValue("id")
	if !wire.ValidID(id) {
		wire.Reject(w, 400, "некорректный ID сдачи")
		return submission, false
	}
	if err := wire.Call(r.Context(), g.client, "GET", g.storeURL+"/submissions/"+id, "", nil, &submission); err != nil {
		respondUpstream(w, "Store", err)
		return submission, false
	}
	return submission, true
}

func (g gateway) analyze(w http.ResponseWriter, r *http.Request, submission wire.Submission, status int) {
	body, err := json.Marshal(submission)
	if err != nil {
		wire.Internal(w, err)
		return
	}
	var report wire.Report
	if err := wire.Call(r.Context(), g.client, "POST", g.analyzeURL+"/reports", "application/json", bytes.NewReader(body), &report); err != nil {
		problem := wire.UpstreamError("Analyze", err)
		if problem.Status < 500 {
			problem.Status = 502
		}
		problem.SubmissionID = submission.ID
		problem.Message = "Сдача сохранена. Проверку можно повторить по её ID. " + problem.Message
		wire.JSON(w, problem.Status, problem)
		return
	}
	w.Header().Set("Location", "/reports/"+report.ID)
	wire.JSON(w, status, report)
}

func (g gateway) report(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !wire.ValidID(id) {
		wire.Reject(w, 400, "некорректный ID сдачи")
		return
	}
	var report wire.Report
	if err := wire.Call(r.Context(), g.client, "GET", g.analyzeURL+"/reports/"+id, "", nil, &report); err != nil {
		respondUpstream(w, "Analyze", err)
		return
	}
	wire.JSON(w, 200, report)
}

func (g gateway) reports(w http.ResponseWriter, r *http.Request) {
	summary, err := g.summary(r, r.PathValue("assignment"))
	if err != nil {
		respondUpstream(w, "Analyze", err)
		return
	}
	wire.JSON(w, 200, summary)
}

func (g gateway) summary(r *http.Request, assignment string) (assignmentSummary, error) {
	var summary assignmentSummary
	if !wire.ValidAssignment(assignment) {
		return summary, wire.Problem{Status: 400, Message: "некорректный код задания"}
	}
	path := "/assignments/" + url.PathEscape(assignment)
	var submissions []wire.Submission
	storeErr := wire.Call(r.Context(), g.client, "GET", g.storeURL+path+"/submissions", "", nil, &submissions)
	if err := wire.Call(r.Context(), g.client, "GET", g.analyzeURL+path+"/reports", "", nil, &summary.Summary); err != nil {
		return summary, err
	}
	if storeErr != nil {
		summary.PendingError = "Ожидающие сдачи недоступны. " + wire.UpstreamError("Store", storeErr).Message
		return summary, nil
	}
	checked := make(map[string]bool, len(summary.Reports))
	for _, report := range summary.Reports {
		checked[report.ID] = true
	}
	summary.Pending = []wire.Submission{}
	for _, submission := range submissions {
		if !checked[submission.ID] {
			summary.Pending = append(summary.Pending, submission)
		}
	}
	sort.SliceStable(summary.Pending, func(i, j int) bool {
		return summary.Pending[i].ReceivedAt.After(summary.Pending[j].ReceivedAt)
	})
	return summary, nil
}

func (g gateway) dashboard(w http.ResponseWriter, r *http.Request) {
	assignment := strings.TrimSpace(r.URL.Query().Get("assignment_id"))
	page := dashboardPage{Assignment: assignment}
	status := http.StatusOK
	if assignment != "" {
		summary, err := g.summary(r, assignment)
		if err != nil {
			problem := wire.UpstreamError("Analyze", err)
			status, page.Error = problem.Status, problem.Message
		} else {
			page.Summary = &summary
		}
	}
	renderDashboard(w, status, page)
}

func respondUpstream(w http.ResponseWriter, service string, err error) {
	problem := wire.UpstreamError(service, err)
	wire.JSON(w, problem.Status, problem)
}
