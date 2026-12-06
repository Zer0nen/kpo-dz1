package wire

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"time"
)

const MaxArtifact = 5 << 20
const MaxUpload = MaxArtifact + (64 << 10)

var idPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
var assignmentPattern = regexp.MustCompile(`^[\pL\pN_-]{1,64}$`)

func ValidID(id string) bool         { return idPattern.MatchString(id) }
func ValidAssignment(id string) bool { return assignmentPattern.MatchString(id) }

type Submission struct {
	ID         string    `json:"submission_id"`
	Student    string    `json:"student"`
	Assignment string    `json:"assignment_id"`
	Filename   string    `json:"filename"`
	Bytes      int       `json:"bytes"`
	ReceivedAt time.Time `json:"received_at"`
}

type Report struct {
	Submission
	Status    string    `json:"status"`
	Success   bool      `json:"success"`
	Details   []string  `json:"details"`
	CheckedAt time.Time `json:"checked_at"`
}

type Summary struct {
	Assignment string   `json:"assignment_id"`
	Total      int      `json:"total"`
	Passed     int      `json:"passed"`
	Failed     int      `json:"failed"`
	Reports    []Report `json:"reports"`
}

type Problem struct {
	Status       int    `json:"-"`
	Message      string `json:"error"`
	SubmissionID string `json:"submission_id,omitempty"`
}

func (p Problem) Error() string { return p.Message }

func JSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("запись HTTP-ответа: %v", err)
	}
}

func Reject(w http.ResponseWriter, status int, message string) {
	JSON(w, status, Problem{Message: message})
}

func Internal(w http.ResponseWriter, err error) {
	log.Print(err)
	Reject(w, http.StatusInternalServerError, "ошибка хранения данных")
}

func Env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func Serve(address string, handler http.Handler) {
	server := &http.Server{
		Addr: address, Handler: handler, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second,
	}
	log.Printf("HTTP на %s", address)
	log.Fatal(server.ListenAndServe())
}

func Call(ctx context.Context, client *http.Client, method, url, contentType string, body io.Reader, target any) error {
	request, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return err
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		problem := Problem{Status: response.StatusCode, Message: http.StatusText(response.StatusCode)}
		if err := json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&problem); isTimeout(err) {
			return err
		}
		return problem
	}
	if raw, ok := target.(*[]byte); ok {
		data, err := io.ReadAll(io.LimitReader(response.Body, MaxArtifact+1))
		if len(data) > MaxArtifact {
			return Problem{Status: 502, Message: "ответ с артефактом превышает лимит"}
		}
		*raw = data
		return err
	}
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		if isTimeout(err) {
			return err
		}
		return Problem{Status: 502, Message: "сервис вернул некорректный JSON"}
	}
	return nil
}

func UpstreamError(service string, err error) Problem {
	var problem Problem
	if errors.As(err, &problem) {
		if problem.Status >= 400 && problem.Status < 500 {
			return problem
		}
		if problem.Status == 503 || problem.Status == 504 {
			return problem
		}
		return Problem{Status: 502, Message: service + " вернул ошибку"}
	}
	if isTimeout(err) {
		return Problem{Status: 504, Message: service + " не ответил вовремя"}
	}
	return Problem{Status: 503, Message: service + " недоступен"}
}

func isTimeout(err error) bool {
	var timeout interface{ Timeout() bool }
	return errors.Is(err, context.DeadlineExceeded) || errors.As(err, &timeout) && timeout.Timeout()
}
