package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"vyshbuild/internal/wire"
)

type store struct{ directory string }

func main() {
	s := store{directory: wire.Env("STORE_DIR", "data/store")}
	if err := os.MkdirAll(s.directory, 0750); err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /submissions", s.save)
	mux.HandleFunc("GET /submissions/{id}", s.metadata)
	mux.HandleFunc("GET /assignments/{assignment}/submissions", s.list)
	mux.HandleFunc("GET /artifacts/{id}", s.artifact)
	wire.Serve(wire.Env("ADDR", ":8081"), mux)
}

func (s store) save(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, wire.MaxUpload)
	if err := r.ParseMultipartForm(wire.MaxUpload); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			wire.Reject(w, 413, "тело запроса превышает лимит")
		} else {
			wire.Reject(w, 400, "ожидается multipart/form-data с полями student, assignment_id и file")
		}
		return
	}
	defer r.MultipartForm.RemoveAll()
	student := strings.TrimSpace(r.PostForm.Get("student"))
	assignment := strings.TrimSpace(r.PostForm.Get("assignment_id"))
	if !validLabel(student, 120) || !wire.ValidAssignment(assignment) {
		wire.Reject(w, 400, "укажите имя студента до 120 символов и код задания из букв, цифр, дефисов или подчёркиваний")
		return
	}
	if len(r.MultipartForm.File["file"]) != 1 {
		wire.Reject(w, 400, "приложите один файл в поле file")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		wire.Reject(w, 400, "не удалось прочитать файл из запроса")
		return
	}
	defer file.Close()
	name := filepath.Base(strings.ReplaceAll(header.Filename, "\\", "/"))
	if !validLabel(name, 255) || name == "." || name == ".." || strings.ContainsAny(name, "/\\") {
		wire.Reject(w, 400, "некорректное имя файла")
		return
	}
	if header.Size > wire.MaxArtifact {
		wire.Reject(w, 413, "размер артефакта превышает 5 МиБ")
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, wire.MaxArtifact+1))
	if err != nil {
		wire.Internal(w, err)
		return
	}
	if len(data) > wire.MaxArtifact {
		wire.Reject(w, 413, "размер артефакта превышает 5 МиБ")
		return
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		wire.Internal(w, err)
		return
	}
	submission := wire.Submission{
		ID: hex.EncodeToString(id), Student: student, Assignment: assignment,
		Filename: name, Bytes: len(data), ReceivedAt: time.Now().UTC(),
	}
	if err := s.write(submission, data); err != nil {
		wire.Internal(w, err)
		return
	}
	wire.JSON(w, 201, submission)
}

func validLabel(label string, max int) bool {
	return label != "" && utf8.ValidString(label) && utf8.RuneCountInString(label) <= max &&
		strings.IndexFunc(label, unicode.IsControl) < 0
}

func (s store) write(submission wire.Submission, data []byte) error {
	metadata, err := json.Marshal(submission)
	if err != nil {
		return err
	}
	pending, err := os.MkdirTemp(s.directory, ".upload-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(pending)
	if err := os.WriteFile(filepath.Join(pending, "artifact"), data, 0600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(pending, "metadata.json"), metadata, 0600); err != nil {
		return err
	}
	return os.Rename(pending, filepath.Join(s.directory, submission.ID))
}

func (s store) metadata(w http.ResponseWriter, r *http.Request) {
	submission, ok := s.find(w, r.PathValue("id"))
	if ok {
		wire.JSON(w, 200, submission)
	}
}

func (s store) list(w http.ResponseWriter, r *http.Request) {
	assignment := r.PathValue("assignment")
	if !wire.ValidAssignment(assignment) {
		wire.Reject(w, 400, "некорректный код задания")
		return
	}
	entries, err := os.ReadDir(s.directory)
	if err != nil {
		wire.Internal(w, err)
		return
	}
	submissions := []wire.Submission{}
	for _, entry := range entries {
		if !entry.IsDir() || !wire.ValidID(entry.Name()) {
			continue
		}
		submission, err := s.read(entry.Name())
		if err != nil {
			wire.Internal(w, err)
			return
		}
		if submission.Assignment == assignment {
			submissions = append(submissions, submission)
		}
	}
	wire.JSON(w, 200, submissions)
}

func (s store) artifact(w http.ResponseWriter, r *http.Request) {
	submission, ok := s.find(w, r.PathValue("id"))
	if !ok {
		return
	}
	file, err := os.Open(filepath.Join(s.directory, submission.ID, "artifact"))
	if err != nil {
		wire.Internal(w, err)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": submission.Filename}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, submission.Filename, submission.ReceivedAt, file)
}

func (s store) find(w http.ResponseWriter, id string) (wire.Submission, bool) {
	var submission wire.Submission
	if !wire.ValidID(id) {
		wire.Reject(w, 400, "некорректный ID сдачи")
		return submission, false
	}
	submission, err := s.read(id)
	if errors.Is(err, os.ErrNotExist) {
		wire.Reject(w, 404, "сдача не найдена")
		return submission, false
	}
	if err != nil {
		wire.Internal(w, err)
		return submission, false
	}
	return submission, true
}

func (s store) read(id string) (wire.Submission, error) {
	var submission wire.Submission
	data, err := os.ReadFile(filepath.Join(s.directory, id, "metadata.json"))
	if err == nil {
		err = json.Unmarshal(data, &submission)
	}
	if err == nil && submission.ID != id {
		err = errors.New("метаданные сдачи повреждены")
	}
	return submission, err
}
