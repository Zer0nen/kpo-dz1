package app_test

import (
	"errors"
	"math"
	"testing"

	"pos/app"
	"pos/domain"
)

type repositoryStub struct {
	book      *domain.Gradebook
	loadError error
	saveError error
	loads     int
	saves     int
}

func (r *repositoryStub) Load() (*domain.Gradebook, error) {
	r.loads++
	return r.book, r.loadError
}

func (r *repositoryStub) Save(book *domain.Gradebook) error {
	r.saves++
	r.book = book
	return r.saveError
}

type calculatorStub struct {
	calls int
	err   error
	score float64
}

func (c *calculatorStub) Calculate(criteria []domain.Criterion, evaluations []domain.Evaluation) (domain.Result, error) {
	c.calls++
	return domain.Result{Score: c.score, Complete: true}, c.err
}

func newService() (*app.Service, *repositoryStub) {
	repository := &repositoryStub{book: domain.NewGradebook()}
	return app.NewService(repository, domain.StrictWeighted{}, domain.CurrentWeighted{}), repository
}

func TestServiceLifecycle(t *testing.T) {
	service, repository := newService()
	student, err := service.AddStudent("Иван")
	if err != nil || student.ID() != 1 {
		t.Fatal("студент не добавлен")
	}
	service.AddStudent("Мария")
	criterion, err := service.AddCriterion("Проект", 20, 1)
	if err != nil || criterion.ID() != 1 {
		t.Fatal("критерий не добавлен")
	}
	overview, err := service.Overview()
	if err != nil || len(overview.Students) != 2 || len(overview.Criteria) != 1 {
		t.Fatal("неверный обзор ведомости")
	}
	if err := service.SetEvaluation(1, 1, 10); err != nil {
		t.Fatal(err)
	}
	if err := service.SetEvaluation(2, 1, 20); err != nil {
		t.Fatal(err)
	}
	rows, err := service.Results(0, "strict")
	if err != nil || len(rows) != 2 || rows[0].StudentID != 1 || rows[0].Name != "Иван" || rows[0].Mode != "strict" || rows[0].Result.Score != 5 || rows[1].Result.Score != 10 {
		t.Fatalf("неверный отчёт: %+v, %v", rows, err)
	}
	rows, err = service.Results(2, "current")
	if err != nil || len(rows) != 1 || rows[0].StudentID != 2 || !rows[0].Result.Complete {
		t.Fatal("неверная выборка одного студента")
	}
	saves := repository.saves
	if err := service.SetEvaluation(1, 1, 21); err == nil || repository.saves != saves {
		t.Fatal("ошибка домена вызвала сохранение")
	}
	evaluations, err := service.Evaluations(1)
	if err != nil || len(evaluations) != 1 || evaluations[0].Score() != 10 {
		t.Fatal("неверная оценка после отказа")
	}
	if err := service.RemoveEvaluation(1, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Results(1, "strict"); err == nil {
		t.Fatal("строгий отчёт не заметил снятия")
	}
	rows, err = service.Results(1, "current")
	if err != nil || rows[0].Result.Complete || rows[0].Result.Missing != 1 || rows[0].Result.Score != 0 {
		t.Fatal("неверный текущий результат после снятия")
	}
	if _, err := service.Results(99, "current"); err == nil {
		t.Fatal("выбран несуществующий студент")
	}
}

func TestDomainErrorsDoNotSave(t *testing.T) {
	service, repository := newService()
	for _, operation := range []func() error{
		func() error { _, err := service.AddStudent(" "); return err },
		func() error { _, err := service.AddCriterion("Проект", 0, 1); return err },
		func() error { return service.SetEvaluation(99, 1, 5) },
		func() error { return service.RemoveEvaluation(99, 1) },
	} {
		if err := operation(); err == nil || repository.saves != 0 {
			t.Fatal("неверная операция должна давать ошибку без Save")
		}
	}
	if _, err := service.Evaluations(99); err == nil {
		t.Fatal("оценки несуществующего студента доступны")
	}
	if rows, err := service.Results(0, "strict"); err != nil || len(rows) != 0 {
		t.Fatal("новая ведомость должна давать пустой отчёт")
	}
}

func TestRepositoryErrorsPropagate(t *testing.T) {
	service, repository := newService()
	failure := errors.New("ошибка хранилища")
	operations := []func() error{
		func() error { _, err := service.AddStudent("Иван"); return err },
		func() error { _, err := service.AddCriterion("Проект", 10, 1); return err },
		func() error { return service.SetEvaluation(1, 1, 5) },
		func() error { return service.RemoveEvaluation(1, 1) },
		func() error { _, err := service.Overview(); return err },
		func() error { _, err := service.Evaluations(1); return err },
		func() error { _, err := service.Results(0, "strict"); return err },
	}
	repository.loadError = failure
	for _, operation := range operations {
		if err := operation(); !errors.Is(err, failure) || repository.saves != 0 {
			t.Fatal("ошибка Load потеряна либо вызван Save")
		}
	}
	repository.loadError = nil
	repository.saveError = failure
	for _, operation := range operations[:4] {
		if err := operation(); !errors.Is(err, failure) {
			t.Fatalf("ошибка Save потеряна: %v", err)
		}
	}
}

func TestCalculatorInjection(t *testing.T) {
	repository := &repositoryStub{book: domain.NewGradebook()}
	repository.book.AddStudent("Иван")
	strict := &calculatorStub{score: 9}
	current := &calculatorStub{score: 4}
	service := app.NewService(repository, strict, current)
	for mode, score := range map[string]float64{"strict": 9, "current": 4} {
		rows, err := service.Results(1, mode)
		if err != nil || len(rows) != 1 || math.Abs(rows[0].Result.Score-score) > 1e-12 {
			t.Fatal("не выполнено решение внедрённой стратегии")
		}
	}
	if strict.calls != 1 || current.calls != 1 {
		t.Fatal("выбрана неверная стратегия")
	}
	failure := errors.New("ошибка калькулятора")
	strict.err = failure
	if _, err := service.Results(1, "strict"); !errors.Is(err, failure) {
		t.Fatal("причина ошибки калькулятора потеряна")
	}
	loads := repository.loads
	if _, err := service.Results(1, "unknown"); err == nil || repository.loads != loads {
		t.Fatal("неверный режим должен отклоняться до загрузки")
	}
}
