package domain_test

import (
	"math"
	"reflect"
	"testing"

	"pos/domain"
)

func TestGradebookStudentsAndCriteria(t *testing.T) {
	for _, book := range []*domain.Gradebook{domain.NewGradebook(), {}} {
		if len(book.Students()) != 0 || len(book.Criteria()) != 0 {
			t.Fatal("новая ведомость должна быть пустой")
		}
		if _, err := book.AddStudent(" \t "); err == nil {
			t.Fatal("принято пустое имя")
		}
		for id := 1; id <= 3; id++ {
			student, err := book.AddStudent("  Иван Петров  ")
			if err != nil || student.ID() != id || student.Name() != "Иван Петров" {
				t.Fatalf("неверная регистрация студента: %+v, %v", student, err)
			}
		}
		if _, err := book.Student(99); err == nil {
			t.Fatal("несуществующий студент найден")
		}
		criterion, err := book.AddCriterion("  Проект  ", 20, 60)
		if err != nil || criterion.ID() != 1 || criterion.Name() != "Проект" || criterion.MaxScore() != 20 || criterion.Weight() != 60 {
			t.Fatalf("неверный критерий: %+v, %v", criterion, err)
		}
		for id, student := range book.Students() {
			found, err := book.Student(id + 1)
			if err != nil || found != student {
				t.Fatal("нарушены идентичность или порядок студентов")
			}
		}
	}
}

func TestCriterionValidationPreservesState(t *testing.T) {
	book := domain.NewGradebook()
	bad := []float64{-1, 0, math.NaN(), math.Inf(1), math.Inf(-1)}
	for _, value := range bad {
		if _, err := book.AddCriterion("Проект", value, 1); err == nil {
			t.Fatalf("принят максимум %g", value)
		}
		if _, err := book.AddCriterion("Проект", 10, value); err == nil {
			t.Fatalf("принят вес %g", value)
		}
	}
	if _, err := book.AddCriterion(" ", 10, 1); err == nil {
		t.Fatal("принято пустое название")
	}
	first, err := book.AddCriterion("Первый", 10, math.MaxFloat64)
	if err != nil || first.ID() != 1 {
		t.Fatal("неверный номер после отказов")
	}
	if _, err := book.AddCriterion("Второй", 10, math.MaxFloat64); err == nil {
		t.Fatal("переполнение суммы весов не обнаружено")
	}
	if len(book.Criteria()) != 1 || book.Criteria()[0] != first {
		t.Fatal("отказ изменил рубрикатор")
	}
	next, err := book.AddCriterion("Третий", 10, 1)
	if err != nil || next.ID() != 2 {
		t.Fatal("отказ занял номер")
	}
}

func TestEvaluationLifecycle(t *testing.T) {
	book := domain.NewGradebook()
	book.AddStudent("Иван")
	book.AddStudent("Мария")
	book.AddCriterion("Задание", 10, 40)
	book.AddCriterion("Проект", 20, 60)
	for _, entry := range []struct {
		student, criterion int
		score              float64
	}{{1, 2, 10}, {1, 1, 0}, {2, 1, 10}} {
		if err := book.SetEvaluation(entry.student, entry.criterion, entry.score); err != nil {
			t.Fatal(err)
		}
	}
	before, _ := book.Evaluations(1)
	if len(before) != 2 || before[0].CriterionID() != 1 || before[0].Score() != 0 || before[1].Score() != 10 || before[1].StudentID() != 1 {
		t.Fatalf("неверный список оценок: %+v", before)
	}
	for _, score := range []float64{-1, 21, math.NaN(), math.Inf(1), math.Inf(-1)} {
		if err := book.SetEvaluation(1, 2, score); err == nil {
			t.Fatalf("принят неверный балл %g", score)
		}
	}
	for _, pair := range [][2]int{{99, 1}, {1, 99}, {0, 1}, {1, 0}} {
		if err := book.SetEvaluation(pair[0], pair[1], 5); err == nil {
			t.Fatal("принята несуществующая ссылка")
		}
	}
	after, _ := book.Evaluations(1)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("ошибка изменила оценки")
	}
	if err := book.SetEvaluation(1, 2, 20); err != nil {
		t.Fatal(err)
	}
	after, _ = book.Evaluations(1)
	if len(after) != 2 || after[1].Score() != 20 {
		t.Fatal("исправление должно заменить значение")
	}
	if err := book.RemoveEvaluation(1, 2); err != nil {
		t.Fatal(err)
	}
	if err := book.RemoveEvaluation(1, 2); err == nil {
		t.Fatal("повторное снятие должно сообщать об отсутствии оценки")
	}
	if err := book.RemoveEvaluation(99, 1); err == nil {
		t.Fatal("несуществующий студент принят при снятии")
	}
	if _, err := book.Evaluations(99); err == nil {
		t.Fatal("получен список несуществующего студента")
	}
	other, _ := book.Evaluations(2)
	if len(other) != 1 || other[0].Score() != 10 {
		t.Fatal("изменены оценки другого студента")
	}
}

func TestReturnedCollectionsAreIndependent(t *testing.T) {
	book := domain.NewGradebook()
	book.AddStudent("Иван")
	book.AddCriterion("Проект", 10, 1)
	book.SetEvaluation(1, 1, 7)
	students := book.Students()
	criteria := book.Criteria()
	evaluations, _ := book.Evaluations(1)
	students[0] = domain.Student{}
	criteria[0] = domain.Criterion{}
	evaluations[0] = domain.Evaluation{}
	stored, _ := book.Evaluations(1)
	if book.Students()[0].ID() != 1 || book.Criteria()[0].ID() != 1 || stored[0].Score() != 7 {
		t.Fatal("внешняя замена элемента изменила модель")
	}
}
