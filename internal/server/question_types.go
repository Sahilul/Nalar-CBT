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
	11: "Matrix teks",
	12: "Matrix checkbox",
	13: "Mengelompokkan",
	14: "Isi rumpang",
	15: "Pilihan ganda citra",
	16: "Label gambar",
}
