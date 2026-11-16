package adapters

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"pos/app"
)

type Console struct {
	service *app.Service
	input   *bufio.Scanner
	out     io.Writer
}

func NewConsole(service *app.Service, input io.Reader, out io.Writer) *Console {
	return &Console{service: service, input: bufio.NewScanner(input), out: out}
}

func (c *Console) Run() error {
	fmt.Fprintln(c.out, "ПОС — преподавательская оценка студентов")
	c.help()
	for {
		line, err := c.read("> ")
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		args := strings.Fields(line)
		if len(args) == 0 {
			continue
		}
		if len(args) == 1 && args[0] == "exit" {
			return nil
		}
		if err := c.execute(args); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			if c.input.Err() != nil {
				return err
			}
			fmt.Fprintln(c.out, "Ошибка:", err)
		}
	}
}

func (c *Console) execute(args []string) error {
	if args[0] == "result" || args[0] == "report" || args[0] == "export" {
		return c.results(args)
	}
	switch strings.Join(args, " ") {
	case "help":
		c.help()
	case "student add":
		name, err := c.read("Имя студента: ")
		if err != nil {
			return err
		}
		student, err := c.service.AddStudent(name)
		if err != nil {
			return err
		}
		fmt.Fprintf(c.out, "Добавлен студент #%d: %s\n", student.ID(), student.Name())
	case "criterion add":
		name, err := c.read("Название критерия: ")
		if err != nil {
			return err
		}
		maxScore, err := c.number("Максимальный балл: ")
		if err != nil {
			return err
		}
		weight, err := c.number("Вес: ")
		if err != nil {
			return err
		}
		criterion, err := c.service.AddCriterion(name, maxScore, weight)
		if err != nil {
			return err
		}
		fmt.Fprintf(c.out, "Добавлен критерий #%d: %s\n", criterion.ID(), criterion.Name())
	case "student list", "criterion list":
		overview, err := c.service.Overview()
		if err != nil {
			return err
		}
		if args[0] == "student" {
			fmt.Fprintln(c.out, "Студентов:", len(overview.Students))
			for _, student := range overview.Students {
				fmt.Fprintf(c.out, "#%d: %s\n", student.ID(), student.Name())
			}
		} else {
			fmt.Fprintln(c.out, "Критериев:", len(overview.Criteria))
			for _, criterion := range overview.Criteria {
				fmt.Fprintf(c.out, "#%d: %s; максимум %g; вес %g\n", criterion.ID(), criterion.Name(), criterion.MaxScore(), criterion.Weight())
			}
		}
	case "grade set", "grade remove":
		studentID, err := c.id("ID студента: ")
		if err != nil {
			return err
		}
		criterionID, err := c.id("ID критерия: ")
		if err != nil {
			return err
		}
		if args[1] == "set" {
			score, err := c.number("Балл: ")
			if err != nil {
				return err
			}
			if err := c.service.SetEvaluation(studentID, criterionID, score); err != nil {
				return err
			}
			fmt.Fprintln(c.out, "Оценка сохранена. Повторный set заменяет прежнюю оценку.")
		} else {
			if err := c.service.RemoveEvaluation(studentID, criterionID); err != nil {
				return err
			}
			fmt.Fprintln(c.out, "Оценка снята.")
		}
	case "grade list":
		studentID, err := c.id("ID студента: ")
		if err != nil {
			return err
		}
		evaluations, err := c.service.Evaluations(studentID)
		if err != nil {
			return err
		}
		fmt.Fprintln(c.out, "Выставленных оценок:", len(evaluations))
		for _, evaluation := range evaluations {
			fmt.Fprintf(c.out, "Критерий #%d: %g\n", evaluation.CriterionID(), evaluation.Score())
		}
	default:
		return fmt.Errorf("неизвестная команда или лишние параметры; введите help")
	}
	return nil
}

func (c *Console) results(args []string) error {
	if len(args) > 2 {
		return fmt.Errorf("формат: %s [strict|current]", args[0])
	}
	mode := "strict"
	if len(args) == 2 {
		mode = args[1]
	}
	studentID := 0
	if args[0] == "result" {
		var err error
		studentID, err = c.id("ID студента: ")
		if err != nil {
			return err
		}
	}
	rows, err := c.service.Results(studentID, mode)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		fmt.Fprintln(c.out, "Студентов пока нет.")
		return nil
	}
	if args[0] == "export" {
		path, err := c.read("Путь нового CSV-файла: ")
		if err != nil {
			return err
		}
		if err := ExportCSV(path, rows); err != nil {
			return err
		}
		fmt.Fprintln(c.out, "Результаты выгружены:", path)
		return nil
	}
	for _, row := range rows {
		status := "все оценки выставлены"
		if !row.Result.Complete {
			status = fmt.Sprintf("пропущено критериев: %d", row.Result.Missing)
		}
		fmt.Fprintf(c.out, "#%d %s: %.2f/10; %s; %s\n", row.StudentID, row.Name, row.Result.Score, row.Mode, status)
	}
	return nil
}

func (c *Console) read(prompt string) (string, error) {
	fmt.Fprint(c.out, prompt)
	if c.input.Scan() {
		return strings.TrimSpace(c.input.Text()), nil
	}
	if err := c.input.Err(); err != nil {
		return "", err
	}
	return "", io.EOF
}

func (c *Console) id(prompt string) (int, error) {
	text, err := c.read(prompt)
	if err != nil {
		return 0, err
	}
	id, err := strconv.Atoi(text)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("ID должен быть положительным целым числом")
	}
	return id, nil
}

func (c *Console) number(prompt string) (float64, error) {
	text, err := c.read(prompt)
	if err != nil {
		return 0, err
	}
	number, err := strconv.ParseFloat(strings.ReplaceAll(text, ",", "."), 64)
	if err != nil {
		return 0, fmt.Errorf("введите число; дробная часть отделяется точкой или запятой")
	}
	return number, nil
}

func (c *Console) help() {
	fmt.Fprint(c.out, `student add / student list — добавить студента / список
criterion add / criterion list — добавить критерий / рубрикатор
grade set / grade remove / grade list — выставить или исправить / снять / показать оценки
result [strict|current] — результат одного студента
report [strict|current] — результаты всех студентов
export [strict|current] — экспорт результатов в новый CSV-файл
help / exit — справка / выход
Параметры вводятся по запросу, каждый с новой строки.
strict требует все оценки; current считает пропуски нулевыми вкладами.
`)
}
