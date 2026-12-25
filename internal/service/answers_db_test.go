package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Database yang tidak menjawab tidak boleh dilaporkan sebagai ujian yang tidak
// ada atau sudah ditutup.
func TestSimpanJawabanSaatDatabaseMati(t *testing.T) {
	ctx, henti := context.WithTimeout(context.Background(), 5*time.Second)
	defer henti()
	pool, err := pgxpool.New(ctx, "postgres://uji@127.0.0.1:1/uji?sslmode=disable&connect_timeout=2")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	_, err = NewExamService(pool, nil).SaveAnswerChecked(ctx, AnswerInput{AttemptID: uuid.New(), QuestionID: uuid.New()})
	if err == nil || errors.Is(err, ErrAttemptNotFound) || errors.Is(err, ErrAnswerClosed) {
		t.Fatalf("galat %v, mau galat koneksi", err)
	}
}
