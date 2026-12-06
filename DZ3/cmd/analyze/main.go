package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"vyshbuild/internal/wire"
)

type analyzer struct {
	directory string
	storeURL  string
	client    *http.Client
	mu        sync.Mutex
}

func main() {
	a := &analyzer{
		directory: wire.Env("REPORT_DIR", "data/reports"),
		storeURL:  wire.Env("STORE_URL", "http://127.0.0.1:8081"),
		client:    &http.Client{Timeout: 3 * time.Second},
	}
	if err := os.MkdirAll(a.directory, 0750); err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /reports", a.create)
	mux.HandleFunc("GET /reports/{id}", a.get)
	mux.HandleFunc("GET /assignments/{assignment}/reports", a.summary)
	wire.Serve(wire.Env("ADDR", ":8082"), mux)
}

func (a *analyzer) create(w http.ResponseWriter, r *http.Request) {
	var submission wire.Submission
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	if err := decoder.Decode(&submission); err != nil || decoder.Decode(new(any)) != io.EOF ||
		!wire.ValidID(submission.ID) || !wire.ValidAssignment(submission.Assignment) || submission.Filename == "" ||
		submission.Student == "" || submission.ReceivedAt.IsZero() || submission.Bytes < 0 || submission.Bytes > wire.MaxArtifact {
		wire.Reject(w, 400, "некорректные метаданные сдачи")
		return
	}
	report, err := a.read(submission.ID)
	if err == nil {
		wire.JSON(w, 200, report)
		return
	}
	if !errors.Is(err, os.ErrNotExist) {
		wire.Internal(w, err)
		return
	}
	var data []byte
	if err := wire.Call(r.Context(), a.client, "GET", a.storeURL+"/artifacts/"+submission.ID, "", nil, &data); err != nil {
		problem := wire.UpstreamError("Store", err)
		wire.JSON(w, problem.Status, problem)
		return
	}
	if len(data) != submission.Bytes {
		wire.Reject(w, 502, "размер артефакта не совпадает с метаданными сдачи")
		return
	}
	if r.Context().Err() != nil {
		return
	}
	success, details := inspect(submission.Filename, data)
	status := "failed"
	if success {
		status = "passed"
	}
	report = wire.Report{Submission: submission, Status: status, Success: success, Details: details, CheckedAt: time.Now().UTC()}
	if r.Context().Err() != nil {
		return
	}
	report, err = a.save(report)
	if err != nil {
		wire.Internal(w, err)
		return
	}
	wire.JSON(w, 200, report)
}

func (a *analyzer) get(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !wire.ValidID(id) {
		wire.Reject(w, 400, "некорректный ID сдачи")
		return
	}
	report, err := a.read(id)
	if errors.Is(err, os.ErrNotExist) {
		wire.Reject(w, 404, "отчёт не найден")
		return
	}
	if err != nil {
		wire.Internal(w, err)
		return
	}
	wire.JSON(w, 200, report)
}

func (a *analyzer) summary(w http.ResponseWriter, r *http.Request) {
	assignment := r.PathValue("assignment")
	if !wire.ValidAssignment(assignment) {
		wire.Reject(w, 400, "некорректный код задания")
		return
	}
	entries, err := os.ReadDir(a.directory)
	if err != nil {
		wire.Internal(w, err)
		return
	}
	summary := wire.Summary{Assignment: assignment, Reports: []wire.Report{}}
	for _, entry := range entries {
		id, ok := strings.CutSuffix(entry.Name(), ".json")
		if !ok || !wire.ValidID(id) || entry.IsDir() {
			continue
		}
		report, err := a.read(id)
		if err != nil {
			wire.Internal(w, err)
			return
		}
		if report.Assignment == assignment {
			summary.Reports = append(summary.Reports, report)
			if report.Success {
				summary.Passed++
			} else {
				summary.Failed++
			}
		}
	}
	sort.SliceStable(summary.Reports, func(i, j int) bool {
		return summary.Reports[i].ReceivedAt.After(summary.Reports[j].ReceivedAt)
	})
	summary.Total = len(summary.Reports)
	wire.JSON(w, 200, summary)
}

func (a *analyzer) read(id string) (wire.Report, error) {
	var report wire.Report
	data, err := os.ReadFile(filepath.Join(a.directory, id+".json"))
	if err == nil {
		err = json.Unmarshal(data, &report)
	}
	return report, err
}

func (a *analyzer) save(report wire.Report) (wire.Report, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if existing, err := a.read(report.ID); !errors.Is(err, os.ErrNotExist) {
		return existing, err
	}
	file, err := os.CreateTemp(a.directory, ".report-")
	if err != nil {
		return wire.Report{}, err
	}
	defer os.Remove(file.Name())
	writeErr := json.NewEncoder(file).Encode(report)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return wire.Report{}, err
	}
	return report, os.Rename(file.Name(), filepath.Join(a.directory, report.ID+".json"))
}
