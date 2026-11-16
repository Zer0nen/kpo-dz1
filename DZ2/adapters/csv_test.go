package adapters_test

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"pos/adapters"
	"pos/app"
	"pos/domain"
)

func TestCSVExportAndExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "результаты курса.csv")
	rows := []app.ReportRow{
		{StudentID: 1, Name: "Иван, \"Иванов\"\nБПИ", Mode: "current", Result: domain.Result{Score: 3.2, Missing: 1}},
		{StudentID: 2, Name: "Мария", Mode: "strict", Result: domain.Result{Score: 6.2, Complete: true}},
	}
	if err := adapters.ExportCSV(path, rows); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	records, err := csv.NewReader(file).ReadAll()
	file.Close()
	if err != nil {
		t.Fatal(err)
	}
	expected := [][]string{
		{"student_id", "name", "score", "mode", "complete", "missing"},
		{"1", rows[0].Name, "3.20", "current", "false", "1"},
		{"2", "Мария", "6.20", "strict", "true", "0"},
	}
	if !reflect.DeepEqual(records, expected) {
		t.Fatalf("неверное содержимое CSV: %q", records)
	}
	before, _ := os.ReadFile(path)
	if err := adapters.ExportCSV(path, nil); err == nil {
		t.Fatal("существующий файл перезаписан")
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("ошибка экспорта изменила существующий файл")
	}
	if err := adapters.ExportCSV(filepath.Join(t.TempDir(), "нет папки", "out.csv"), rows); err == nil {
		t.Fatal("ошибка создания файла потеряна")
	}
}

func TestMemoryRepository(t *testing.T) {
	first := adapters.NewMemoryRepository()
	second := adapters.NewMemoryRepository()
	book, err := first.Load()
	if err != nil {
		t.Fatal(err)
	}
	book.AddStudent("Иван")
	if err := first.Save(book); err != nil {
		t.Fatal(err)
	}
	loaded, err := first.Load()
	if err != nil || loaded != book || len(loaded.Students()) != 1 {
		t.Fatal("репозиторий не сохранил ведомость")
	}
	other, err := second.Load()
	if err != nil || len(other.Students()) != 0 {
		t.Fatal("разные репозитории разделяют состояние")
	}
}
