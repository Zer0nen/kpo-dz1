package domain

import (
	"fmt"
	"math"
)

type Result struct {
	Score    float64
	Complete bool
	Missing  int
}

type Calculator interface {
	Calculate([]Criterion, []Evaluation) (Result, error)
}

type StrictWeighted struct{}
type CurrentWeighted struct{}

func (StrictWeighted) Calculate(criteria []Criterion, evaluations []Evaluation) (Result, error) {
	result, err := weighted(criteria, evaluations)
	if err != nil {
		return Result{}, err
	}
	if !result.Complete {
		return Result{}, fmt.Errorf("для окончательного результата не хватает оценок: %d", result.Missing)
	}
	return result, nil
}

func (CurrentWeighted) Calculate(criteria []Criterion, evaluations []Evaluation) (Result, error) {
	return weighted(criteria, evaluations)
}

func weighted(criteria []Criterion, evaluations []Evaluation) (Result, error) {
	if len(criteria) == 0 {
		return Result{}, fmt.Errorf("рубрикатор пуст: результат не определён")
	}
	byID := make(map[int]Criterion, len(criteria))
	totalWeight := 0.0
	for _, criterion := range criteria {
		if criterion.id <= 0 || !finite(criterion.maxScore) || criterion.maxScore <= 0 || !finite(criterion.weight) || criterion.weight <= 0 {
			return Result{}, fmt.Errorf("некорректный критерий для расчёта")
		}
		if _, exists := byID[criterion.id]; exists {
			return Result{}, fmt.Errorf("критерий %d повторяется", criterion.id)
		}
		byID[criterion.id] = criterion
		totalWeight += criterion.weight
	}
	if !finite(totalWeight) {
		return Result{}, fmt.Errorf("сумма весов слишком велика")
	}
	scores := make(map[int]float64, len(evaluations))
	studentID := 0
	for _, evaluation := range evaluations {
		criterion, exists := byID[evaluation.criterionID]
		if !exists || !finite(evaluation.score) || evaluation.score < 0 || evaluation.score > criterion.maxScore {
			return Result{}, fmt.Errorf("оценка не соответствует текущему рубрикатору")
		}
		if evaluation.studentID <= 0 || studentID != 0 && studentID != evaluation.studentID {
			return Result{}, fmt.Errorf("расчёт должен содержать оценки одного студента")
		}
		if _, exists := scores[evaluation.criterionID]; exists {
			return Result{}, fmt.Errorf("оценка по критерию %d повторяется", evaluation.criterionID)
		}
		studentID = evaluation.studentID
		scores[evaluation.criterionID] = evaluation.score
	}
	total := 0.0
	for _, criterion := range criteria {
		total += (criterion.weight / totalWeight) * (scores[criterion.id] / criterion.maxScore)
	}
	missing := len(criteria) - len(scores)
	return Result{Score: math.Min(10, total*10), Complete: missing == 0, Missing: missing}, nil
}
