package domain

import (
	"math"
	"math/rand"
	"testing"
)

func TestWeightedStrategies(t *testing.T) {
	book := NewGradebook()
	book.AddStudent("Иван")
	book.AddCriterion("Задание", 10, 40)
	book.AddCriterion("Проект", 20, 60)
	criteria := book.Criteria()
	if _, err := (CurrentWeighted{}).Calculate(nil, nil); err == nil {
		t.Fatal("пустой рубрикатор должен давать ошибку")
	}
	if _, err := (StrictWeighted{}).Calculate(nil, nil); err == nil {
		t.Fatal("строгий расчёт пропустил пустой рубрикатор")
	}
	book.SetEvaluation(1, 1, 8)
	evaluations, _ := book.Evaluations(1)
	current, err := (CurrentWeighted{}).Calculate(criteria, evaluations)
	if err != nil || math.Abs(current.Score-3.2) > 1e-12 || current.Complete || current.Missing != 1 {
		t.Fatalf("неверный текущий результат: %+v, %v", current, err)
	}
	if _, err := (StrictWeighted{}).Calculate(criteria, evaluations); err == nil {
		t.Fatal("строгий расчёт принял неполную ведомость")
	}
	book.SetEvaluation(1, 2, 10)
	evaluations, _ = book.Evaluations(1)
	for _, calculator := range []Calculator{StrictWeighted{}, CurrentWeighted{}} {
		result, err := calculator.Calculate(criteria, evaluations)
		if err != nil || math.Abs(result.Score-6.2) > 1e-12 || !result.Complete || result.Missing != 0 {
			t.Fatalf("неверный полный результат: %+v, %v", result, err)
		}
	}
	book.SetEvaluation(1, 2, 0)
	evaluations, _ = book.Evaluations(1)
	zero, err := (StrictWeighted{}).Calculate(criteria, evaluations)
	if err != nil || !zero.Complete || math.Abs(zero.Score-3.2) > 1e-12 {
		t.Fatal("выставленный ноль не должен считаться пропуском")
	}
	book.RemoveEvaluation(1, 2)
	evaluations, _ = book.Evaluations(1)
	if _, err := (StrictWeighted{}).Calculate(criteria, evaluations); err == nil {
		t.Fatal("снятие оценки не отразилось на полноте")
	}
	book.AddCriterion("Новый", 5, 100)
	current, err = (CurrentWeighted{}).Calculate(book.Criteria(), evaluations)
	if err != nil || current.Missing != 2 || math.Abs(current.Score-1.6) > 1e-12 {
		t.Fatal("новый критерий не включён в текущий рубрикатор")
	}
}

func TestWeightedProperties(t *testing.T) {
	random := rand.New(rand.NewSource(2026))
	for sample := 0; sample < 100; sample++ {
		criteria := make([]Criterion, 5)
		evaluations := make([]Evaluation, 5)
		fraction := random.Float64()
		for i := range criteria {
			criteria[i] = Criterion{id: i + 1, maxScore: 1 + random.Float64()*100, weight: 1 + random.Float64()*100}
			evaluations[i] = Evaluation{studentID: 1, criterionID: i + 1, score: criteria[i].maxScore * fraction}
		}
		first, err := (StrictWeighted{}).Calculate(criteria, evaluations)
		if err != nil || math.Abs(first.Score-10*fraction) > 1e-12 || first.Score < 0 || first.Score > 10 {
			t.Fatalf("нарушена нормировка: %+v, %v", first, err)
		}
		for i := range criteria {
			criteria[i].weight *= 1000
		}
		second, err := (StrictWeighted{}).Calculate(criteria, evaluations)
		if err != nil || math.Abs(first.Score-second.Score) > 1e-12 {
			t.Fatal("масштаб весов изменил результат")
		}
	}
}

func TestCalculatorRejectsInvalidInputs(t *testing.T) {
	valid := Criterion{id: 1, maxScore: 10, weight: 1}
	for _, criterion := range []Criterion{{}, {id: 1, maxScore: 0, weight: 1}, {id: 1, maxScore: 10, weight: math.NaN()}} {
		if _, err := weighted([]Criterion{criterion}, nil); err == nil {
			t.Fatal("принят некорректный критерий")
		}
	}
	if _, err := weighted([]Criterion{valid, valid}, nil); err == nil {
		t.Fatal("принят повторный критерий")
	}
	if _, err := weighted([]Criterion{{id: 1, maxScore: 10, weight: math.MaxFloat64}, {id: 2, maxScore: 10, weight: math.MaxFloat64}}, nil); err == nil {
		t.Fatal("переполнение не обнаружено")
	}
	for _, evaluations := range [][]Evaluation{
		{{studentID: 1, criterionID: 99, score: 5}},
		{{studentID: 1, criterionID: 1, score: 11}},
		{{studentID: 1, criterionID: 1, score: math.NaN()}},
		{{studentID: 0, criterionID: 1, score: 5}},
		{{studentID: 1, criterionID: 1, score: 5}, {studentID: 1, criterionID: 1, score: 6}},
		{{studentID: 1, criterionID: 1, score: 5}, {studentID: 2, criterionID: 2, score: 6}},
	} {
		if _, err := weighted([]Criterion{valid, {id: 2, maxScore: 10, weight: 1}}, evaluations); err == nil {
			t.Fatalf("приняты неверные оценки: %+v", evaluations)
		}
	}
}
