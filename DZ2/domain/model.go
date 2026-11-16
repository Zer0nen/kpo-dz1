package domain

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

type Student struct {
	id   int
	name string
}

func (s Student) ID() int      { return s.id }
func (s Student) Name() string { return s.name }

type Criterion struct {
	id       int
	name     string
	maxScore float64
	weight   float64
}

func (c Criterion) ID() int           { return c.id }
func (c Criterion) Name() string      { return c.name }
func (c Criterion) MaxScore() float64 { return c.maxScore }
func (c Criterion) Weight() float64   { return c.weight }

type Evaluation struct {
	studentID   int
	criterionID int
	score       float64
}

func (e Evaluation) StudentID() int   { return e.studentID }
func (e Evaluation) CriterionID() int { return e.criterionID }
func (e Evaluation) Score() float64   { return e.score }

func newEvaluation(studentID int, criterion Criterion, score float64) (Evaluation, error) {
	if !finite(score) || score < 0 || score > criterion.maxScore {
		return Evaluation{}, fmt.Errorf("балл должен быть конечным числом от 0 до %g", criterion.maxScore)
	}
	return Evaluation{studentID: studentID, criterionID: criterion.id, score: score}, nil
}

type Gradebook struct {
	students        map[int]Student
	criteria        map[int]Criterion
	evaluations     map[int]map[int]Evaluation
	lastStudentID   int
	lastCriterionID int
}

func NewGradebook() *Gradebook {
	return &Gradebook{}
}

func (b *Gradebook) AddStudent(name string) (Student, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Student{}, fmt.Errorf("имя студента не должно быть пустым")
	}
	if b.students == nil {
		b.students = make(map[int]Student)
	}
	b.lastStudentID++
	student := Student{id: b.lastStudentID, name: name}
	b.students[student.id] = student
	return student, nil
}

func (b *Gradebook) AddCriterion(name string, maxScore, weight float64) (Criterion, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Criterion{}, fmt.Errorf("название критерия не должно быть пустым")
	}
	if !finite(maxScore) || maxScore <= 0 || !finite(weight) || weight <= 0 {
		return Criterion{}, fmt.Errorf("максимум и вес должны быть конечными положительными числами")
	}
	total := weight
	for _, criterion := range b.criteria {
		total += criterion.weight
	}
	if !finite(total) {
		return Criterion{}, fmt.Errorf("сумма весов слишком велика")
	}
	if b.criteria == nil {
		b.criteria = make(map[int]Criterion)
	}
	b.lastCriterionID++
	criterion := Criterion{id: b.lastCriterionID, name: name, maxScore: maxScore, weight: weight}
	b.criteria[criterion.id] = criterion
	return criterion, nil
}

func (b *Gradebook) SetEvaluation(studentID, criterionID int, score float64) error {
	if _, err := b.Student(studentID); err != nil {
		return err
	}
	criterion, ok := b.criteria[criterionID]
	if !ok {
		return fmt.Errorf("критерий %d отсутствует в рубрикаторе", criterionID)
	}
	evaluation, err := newEvaluation(studentID, criterion, score)
	if err != nil {
		return err
	}
	if b.evaluations == nil {
		b.evaluations = make(map[int]map[int]Evaluation)
	}
	if b.evaluations[studentID] == nil {
		b.evaluations[studentID] = make(map[int]Evaluation)
	}
	b.evaluations[studentID][criterionID] = evaluation
	return nil
}

func (b *Gradebook) RemoveEvaluation(studentID, criterionID int) error {
	if _, err := b.Student(studentID); err != nil {
		return err
	}
	if _, ok := b.evaluations[studentID][criterionID]; !ok {
		return fmt.Errorf("у студента %d нет оценки по критерию %d", studentID, criterionID)
	}
	delete(b.evaluations[studentID], criterionID)
	return nil
}

func (b *Gradebook) Student(id int) (Student, error) {
	student, ok := b.students[id]
	if !ok {
		return Student{}, fmt.Errorf("студент %d не найден", id)
	}
	return student, nil
}

func (b *Gradebook) Students() []Student {
	students := make([]Student, 0, len(b.students))
	for _, student := range b.students {
		students = append(students, student)
	}
	sort.Slice(students, func(i, j int) bool { return students[i].id < students[j].id })
	return students
}

func (b *Gradebook) Criteria() []Criterion {
	criteria := make([]Criterion, 0, len(b.criteria))
	for _, criterion := range b.criteria {
		criteria = append(criteria, criterion)
	}
	sort.Slice(criteria, func(i, j int) bool { return criteria[i].id < criteria[j].id })
	return criteria
}

func (b *Gradebook) Evaluations(studentID int) ([]Evaluation, error) {
	if _, err := b.Student(studentID); err != nil {
		return nil, err
	}
	evaluations := make([]Evaluation, 0, len(b.evaluations[studentID]))
	for _, evaluation := range b.evaluations[studentID] {
		evaluations = append(evaluations, evaluation)
	}
	sort.Slice(evaluations, func(i, j int) bool { return evaluations[i].criterionID < evaluations[j].criterionID })
	return evaluations, nil
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
