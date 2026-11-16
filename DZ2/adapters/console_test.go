package adapters_test

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pos/adapters"
	"pos/app"
	"pos/domain"
)

func consoleService() *app.Service {
	return app.NewService(adapters.NewMemoryRepository(), domain.StrictWeighted{}, domain.CurrentWeighted{})
}

func TestConsoleScenario(t *testing.T) {
	service := consoleService()
	path := filepath.Join(t.TempDir(), "результаты курса.csv")
	lines := []string{
		"", "report", "student list", "criterion list", "grade list", "99",
		"student add", "Иван Петров", "criterion add", "Домашние задания", "10", "40",
		"criterion add", "Курсовой проект", "20", "60",
		"grade set", "1", "1", "8", "result current", "1",
		"grade set", "1", "2", "10", "result", "1", "grade list", "1",
		"grade set", "1", "2", "21", "report",
		"grade set", "1", "2", "12", "report strict",
		"grade remove", "1", "2", "report", "result current", "1",
		"grade set", "1", "2", "10", "student add", "Мария",
		"export", "export current", path, "student list", "criterion list", "help", "exit",
		"student add", "После выхода",
	}
	var output bytes.Buffer
	console := adapters.NewConsole(service, strings.NewReader(strings.Join(lines, "\n")+"\n"), &output)
	if err := console.Run(); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		"Студентов пока нет", "Студентов: 0", "Критериев: 0", "студент 99 не найден",
		"Добавлен студент #1: Иван Петров", "#1 Иван Петров: 3.20/10", "пропущено критериев: 1",
		"#1 Иван Петров: 6.20/10", "#1 Иван Петров: 6.80/10", "Выставленных оценок: 2",
		"Критерий #2: 10", "балл должен быть конечным числом от 0 до 20", "Оценка снята",
		"не хватает оценок: 1", "#1: Иван Петров", "#2: Мария", "Курсовой проект; максимум 20; вес 60",
		"Результаты выгружены:",
	} {
		if !strings.Contains(output.String(), expected) {
			t.Fatalf("в выводе нет %q\n%s", expected, output.String())
		}
	}
	state, err := service.Overview()
	if err != nil || len(state.Students) != 2 || len(state.Criteria) != 2 {
		t.Fatal("неверное состояние после сценария или exit не остановил ввод")
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	records, err := csv.NewReader(file).ReadAll()
	file.Close()
	if err != nil || len(records) != 3 || records[1][2] != "6.20" || records[1][4] != "true" || records[2][2] != "0.00" || records[2][4] != "false" || records[2][5] != "2" {
		t.Fatalf("CSV не согласован с состоянием ведомости: %v, %v", records, err)
	}
}

func TestInvalidCommandsPreserveState(t *testing.T) {
	cases := []string{
		"unknown\n", "help extra\n", "exit extra\n", "student list extra\n", "criterion list extra\n",
		"student add\n \n", "criterion add\nПроект\ntext\n", "criterion add\nПроект\n10\ntext\n",
		"criterion add\nПроект\n10\n0\n", "criterion add\nПроект\nNaN\n1\n",
		"grade set\ntext\n", "grade set\n0\n", "grade set\n1\ntext\n", "grade set\n1\n99\n5\n",
		"grade set\n1\n1\ntext\n", "grade set\n1\n1\nNaN\n", "grade set\n1\n1\nInf\n",
		"grade set\n1\n1\n-1\n", "grade set\n1\n1\n11\n",
		"grade remove\ntext\n", "grade remove\n1\ntext\n", "grade remove\n1\n99\n",
		"grade list\ntext\n", "grade list\n99\n", "result\ntext\n", "result\n99\n",
		"result unknown\n1\n", "report unknown\n", "report strict extra\n",
		"export unknown\n", "export current extra\n",
	}
	for _, input := range cases {
		t.Run(strings.TrimSpace(input), func(t *testing.T) {
			service := consoleService()
			service.AddStudent("Иван")
			service.AddCriterion("Задание", 10, 1)
			service.SetEvaluation(1, 1, 5)
			var output bytes.Buffer
			if err := adapters.NewConsole(service, strings.NewReader(input), &output).Run(); err != nil {
				t.Fatal(err)
			}
			rows, err := service.Results(0, "strict")
			state, stateErr := service.Overview()
			if err != nil || stateErr != nil || len(rows) != 1 || rows[0].Result.Score != 5 || len(state.Students) != 1 || len(state.Criteria) != 1 || !strings.Contains(output.String(), "Ошибка:") {
				t.Fatalf("ошибка ввода изменила состояние или не показана: %s", output.String())
			}
		})
	}
}

func TestEOFAtEveryPrompt(t *testing.T) {
	inputs := []string{
		"", "student add\n", "criterion add\n", "criterion add\nПроект\n", "criterion add\nПроект\n10\n",
		"grade set\n", "grade set\n1\n", "grade set\n1\n1\n", "grade remove\n", "grade remove\n1\n",
		"grade list\n", "result\n", "export\n",
	}
	for _, input := range inputs {
		service := consoleService()
		service.AddStudent("Иван")
		service.AddCriterion("Проект", 10, 1)
		service.SetEvaluation(1, 1, 5)
		if err := adapters.NewConsole(service, strings.NewReader(input), io.Discard).Run(); err != nil {
			t.Fatalf("EOF должен завершать ввод без ошибки: %q: %v", input, err)
		}
		state, _ := service.Overview()
		rows, err := service.Results(1, "strict")
		if err != nil || len(state.Students) != 1 || len(state.Criteria) != 1 || rows[0].Result.Score != 5 {
			t.Fatalf("EOF изменил ведомость: %q", input)
		}
	}
}

type failingReader struct{ err error }

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }

func TestReadFailuresAndLongLine(t *testing.T) {
	failure := errors.New("ошибка источника")
	for _, prefix := range []string{"", "student add\n", "criterion add\nПроект\n"} {
		input := io.MultiReader(strings.NewReader(prefix), failingReader{err: failure})
		if err := adapters.NewConsole(consoleService(), input, io.Discard).Run(); !errors.Is(err, failure) {
			t.Fatalf("ошибка чтения потеряна: %v", err)
		}
	}
	if err := adapters.NewConsole(consoleService(), strings.NewReader(strings.Repeat("x", 70*1024)), io.Discard).Run(); err == nil {
		t.Fatal("слишком длинная строка должна давать ошибку Scanner")
	}
}

func TestDecimalCommaAndExportFailures(t *testing.T) {
	service := consoleService()
	service.AddStudent("Иван")
	service.AddCriterion("Проект", 10, 1)
	path := filepath.Join(t.TempDir(), "existing.csv")
	if err := os.WriteFile(path, []byte("сохранить"), 0600); err != nil {
		t.Fatal(err)
	}
	input := strings.Join([]string{"grade set", "1", "1", "6,2", "export", path, "export", filepath.Join(t.TempDir(), "нет", "out.csv"), "report", "exit"}, "\n")
	var output bytes.Buffer
	if err := adapters.NewConsole(service, strings.NewReader(input), &output).Run(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "6.20/10") || strings.Count(output.String(), "Ошибка:") != 2 {
		t.Fatalf("ошибки экспорта не обработаны: %s", output.String())
	}
	data, _ := os.ReadFile(path)
	if string(data) != "сохранить" {
		t.Fatal("экспорт затёр существующий файл")
	}
}
