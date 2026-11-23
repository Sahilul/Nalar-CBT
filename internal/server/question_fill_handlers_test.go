package server

import (
	"testing"

	"github.com/google/uuid"

	"nalar/internal/domain/question"
	"nalar/internal/service"
)

func TestBuildQuestionSlots(t *testing.T) {
	limits := []service.BankLimit{
		{QuestionType: int16(question.TypeSingleChoice), MaxQuestions: 3},
		{QuestionType: int16(question.TypeEssay), MaxQuestions: 2},
	}
	qs := []service.Question{
		{ID: uuid.New(), Type: question.TypeSingleChoice, Sequence: 2},
		{ID: uuid.New(), Type: question.TypeEssay, Sequence: 1},
		{ID: uuid.New(), Type: question.TypeMatching, Sequence: 3},
	}
	slots := buildQuestionSlots(limits, qs)
	if len(slots) != 6 {
		t.Fatalf("len = %d, want 6", len(slots))
	}
	if slots[1].Question == nil || slots[1].Question.ID != qs[0].ID {
		t.Errorf("PG sequence 2 harus di nomor 2")
	}
	if slots[3].Question == nil || slots[3].Question.ID != qs[1].ID {
		t.Errorf("uraian harus di nomor uraian pertama (4)")
	}
	if !slots[5].Extra || slots[5].Question.ID != qs[2].ID {
		t.Errorf("menjodohkan harus menjadi nomor tambahan")
	}
	if slots[0].Question != nil || slots[2].Question != nil || slots[4].Question != nil {
		t.Errorf("nomor lain harus kosong")
	}
}

func TestBuildQuestionSlotsNoComposition(t *testing.T) {
	slots := buildQuestionSlots(nil, nil)
	if len(slots) != 0 || slotsHaveComposition(slots) {
		t.Fatalf("tanpa komposisi tidak boleh ada nomor")
	}
}
