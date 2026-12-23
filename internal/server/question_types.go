package server

// questionTypeNames memetakan kode tipe soal ke nama tampilan.
var questionTypeNames = map[int16]string{
	1:  "Pilihan ganda",
	2:  "Uraian",
	3:  "Listening",
	4:  "Pilihan ganda kompleks",
	5:  "Menjodohkan",
	6:  "Isian singkat",
	7:  "Mengurutkan",
	8:  "Benar/Salah",
	9:  "Setuju/Tidak",
	10: "Menjodohkan banyak",
	11: "Matriks teks",
	12: "Matriks centang",
	13: "Mengelompokkan",
	14: "Isi rumpang",
	16: "Label gambar",
}
