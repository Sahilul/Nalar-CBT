package service

import (
	"errors"
	"testing"

	"github.com/google/uuid"
)

// Komposisi bank dibatasi per tipe dan total supaya halaman isi soal tidak
// menyiapkan jutaan nomor.
func TestValidateBankLimits(t *testing.T) {
	base := BankInput{Code: "B1", Name: "Bank", SubjectID: uuid.NewString()}
	cases := []struct {
		name   string
		limits []BankLimit
		ok     bool
	}{
		{"wajar", []BankLimit{{QuestionType: 1, MaxQuestions: 40}}, true},
		{"batas per tipe", []BankLimit{{QuestionType: 1, MaxQuestions: MaxQuestionsPerType}}, true},
		{"lewat per tipe", []BankLimit{{QuestionType: 1, MaxQuestions: MaxQuestionsPerType + 1}}, false},
		{"angka raksasa", []BankLimit{{QuestionType: 1, MaxQuestions: 2000000000}}, false},
		{"lewat total", []BankLimit{{QuestionType: 1, MaxQuestions: 500}, {QuestionType: 2, MaxQuestions: 500}, {QuestionType: 4, MaxQuestions: 1}}, false},
		{"tepat total", []BankLimit{{QuestionType: 1, MaxQuestions: 500}, {QuestionType: 2, MaxQuestions: 500}}, true},
	}
	for _, c := range cases {
		in := base
		in.Limits = c.limits
		err := validateBank(in)
		if c.ok && err != nil {
			t.Errorf("%s: galat %v", c.name, err)
		}
		if !c.ok && !errors.Is(err, ErrValidation) {
			t.Errorf("%s: mau ditolak, galat %v", c.name, err)
		}
	}
}

// Guru hanya boleh bank miliknya; bank terkunci menolak perubahan isi untuk
// semua peran.
func TestCheckAccess(t *testing.T) {
	owner, other := uuid.New(), uuid.New()
	open := &QuestionBank{AuthorID: owner}
	locked := &QuestionBank{AuthorID: owner, IsLocked: true}
	guruOwner := BankActor{UserID: owner, OwnOnly: true}
	guruOther := BankActor{UserID: other, OwnOnly: true}
	admin := BankActor{UserID: other}
	cases := []struct {
		name  string
		b     *QuestionBank
		actor BankActor
		op    BankOp
		want  error
	}{
		{"pemilik ubah", open, guruOwner, BankWrite, nil},
		{"guru lain ubah", open, guruOther, BankWrite, ErrBankNotOwner},
		{"guru lain baca", open, guruOther, BankRead, ErrBankNotOwner},
		{"guru lain pratinjau", open, guruOther, BankPreview, nil},
		{"guru lain pratinjau terkunci", locked, guruOther, BankPreview, ErrBankNotOwner},
		{"guru lain kunci", open, guruOther, BankManage, ErrBankNotOwner},
		{"pemilik ubah terkunci", locked, guruOwner, BankWrite, ErrBankLocked},
		{"admin ubah terkunci", locked, admin, BankWrite, ErrBankLocked},
		{"admin buka kunci", locked, admin, BankManage, nil},
		{"admin baca", open, admin, BankRead, nil},
	}
	for _, c := range cases {
		if err := CheckAccess(c.b, c.actor, c.op); !errors.Is(err, c.want) {
			t.Errorf("%s: galat %v, mau %v", c.name, err, c.want)
		}
	}
}
