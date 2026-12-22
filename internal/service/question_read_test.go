package service

import (
	"testing"

	"nalar/internal/db/gen"
	"nalar/internal/domain/question"
)

// Soal lama yang melanggar aturan simpan (sisi kiri ganda) tetap terbaca,
// supaya guru bisa membetulkannya di editor.
func TestQuestionFromRowKeepsInvalid(t *testing.T) {
	q := questionFromRow(gen.Question{
		QuestionType: int16(question.TypeMatching),
		Payload:      []byte(`{"text":"soal","pairs":[{"left":"Buah","right":"apel"},{"left":"Buah","right":"jeruk"}]}`),
		AnswerKey:    []byte(`{"pairs":[{"left":"Buah","right":"apel"},{"left":"Buah","right":"jeruk"}]}`),
	})
	if q.Payload.Text != "soal" || len(q.Payload.Pairs) != 2 || len(q.AnswerKey.Pairs) != 2 {
		t.Errorf("isi soal hilang: %+v", q)
	}
	if err := validateQuestionInput(QuestionInput{Type: q.Type, Payload: q.Payload, AnswerKey: q.AnswerKey}); err == nil {
		t.Error("sisi kiri ganda seharusnya ditolak saat disimpan")
	}
}
