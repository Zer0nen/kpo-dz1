package app

import (
	"fmt"

	"pos/domain"
)

type Service struct {
	repository Repository
	strict     domain.Calculator
	current    domain.Calculator
}

func NewService(repository Repository, strict, current domain.Calculator) *Service {
	return &Service{repository: repository, strict: strict, current: current}
}

func (s *Service) AddStudent(name string) (domain.Student, error) {
	book, err := s.repository.Load()
	if err != nil {
		return domain.Student{}, err
	}
	student, err := book.AddStudent(name)
	if err != nil {
		return domain.Student{}, err
	}
	return student, s.repository.Save(book)
}

func (s *Service) AddCriterion(name string, maxScore, weight float64) (domain.Criterion, error) {
	book, err := s.repository.Load()
	if err != nil {
		return domain.Criterion{}, err
	}
	criterion, err := book.AddCriterion(name, maxScore, weight)
	if err != nil {
		return domain.Criterion{}, err
	}
	return criterion, s.repository.Save(book)
}

func (s *Service) SetEvaluation(studentID, criterionID int, score float64) error {
	book, err := s.repository.Load()
	if err != nil {
		return err
	}
	if err := book.SetEvaluation(studentID, criterionID, score); err != nil {
		return err
	}
	return s.repository.Save(book)
}

func (s *Service) RemoveEvaluation(studentID, criterionID int) error {
	book, err := s.repository.Load()
	if err != nil {
		return err
	}
	if err := book.RemoveEvaluation(studentID, criterionID); err != nil {
		return err
	}
	return s.repository.Save(book)
}

type Overview struct {
	Students []domain.Student
	Criteria []domain.Criterion
}

func (s *Service) Overview() (Overview, error) {
	book, err := s.repository.Load()
	if err != nil {
		return Overview{}, err
	}
	return Overview{Students: book.Students(), Criteria: book.Criteria()}, nil
}

func (s *Service) Evaluations(studentID int) ([]domain.Evaluation, error) {
	book, err := s.repository.Load()
	if err != nil {
		return nil, err
	}
	return book.Evaluations(studentID)
}

type ReportRow struct {
	StudentID int
	Name      string
	Mode      string
	Result    domain.Result
}

func (s *Service) Results(studentID int, mode string) ([]ReportRow, error) {
	var calculator domain.Calculator
	switch mode {
	case "strict":
		calculator = s.strict
	case "current":
		calculator = s.current
	default:
		return nil, fmt.Errorf("режим должен быть strict или current")
	}
	book, err := s.repository.Load()
	if err != nil {
		return nil, err
	}
	students := book.Students()
	if studentID != 0 {
		student, err := book.Student(studentID)
		if err != nil {
			return nil, err
		}
		students = []domain.Student{student}
	}
	criteria := book.Criteria()
	rows := make([]ReportRow, 0, len(students))
	for _, student := range students {
		evaluations, err := book.Evaluations(student.ID())
		if err != nil {
			return nil, err
		}
		result, err := calculator.Calculate(criteria, evaluations)
		if err != nil {
			return nil, fmt.Errorf("студент %d (%s): %w", student.ID(), student.Name(), err)
		}
		rows = append(rows, ReportRow{StudentID: student.ID(), Name: student.Name(), Mode: mode, Result: result})
	}
	return rows, nil
}
