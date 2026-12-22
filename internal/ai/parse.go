package ai

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
)

// MaxReasonRunes membatasi panjang alasan yang disimpan.
const MaxReasonRunes = 300

// outputSchema adalah JSON schema keluaran untuk keluaran terstruktur.
var outputSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"nilai":       map[string]any{"type": "integer", "description": "Nilai 0 sampai 100."},
		"alasan":      map[string]any{"type": "string", "description": "Alasan singkat dalam bahasa Indonesia."},
		"perlu_dicek": map[string]any{"type": "boolean"},
		"sebab_dicek": map[string]any{"type": "string", "enum": []string{"", FlagInstruction, FlagUnreadable, FlagOffTopic, FlagUnsure}},
	},
	"required":             []string{"nilai", "alasan", "perlu_dicek", "sebab_dicek"},
	"additionalProperties": false,
}

var validFlags = map[string]bool{"": true, FlagInstruction: true, FlagUnreadable: true, FlagOffTopic: true, FlagUnsure: true}

// verdict adalah keluaran model setelah divalidasi.
type verdict struct {
	Score  int
	Reason string
	Flag   string
}

func badOutput(msg string) error {
	return &Error{Kind: KindBadOutput, Msg: "keluaran AI tidak sesuai bentuk: " + msg}
}

// parseVerdict memvalidasi keluaran model. Nilai di luar 0-100 tidak
// dipotong melainkan dianggap keluaran rusak.
func parseVerdict(text string) (verdict, error) {
	body := extractJSON(text)
	if body == "" {
		return verdict{}, badOutput("tidak ada JSON")
	}
	var raw struct {
		Nilai      json.RawMessage `json:"nilai"`
		Alasan     *string         `json:"alasan"`
		PerluDicek *bool           `json:"perlu_dicek"`
		SebabDicek *string         `json:"sebab_dicek"`
	}
	dec := json.NewDecoder(strings.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return verdict{}, badOutput("JSON tidak valid")
	}
	if len(raw.Nilai) == 0 || raw.Alasan == nil || raw.PerluDicek == nil || raw.SebabDicek == nil {
		return verdict{}, badOutput("kunci tidak lengkap")
	}
	// Nilai harus angka JSON, bukan teks "75".
	n := bytes.TrimSpace(raw.Nilai)
	if len(n) == 0 || (n[0] != '-' && (n[0] < '0' || n[0] > '9')) {
		return verdict{}, badOutput("nilai bukan angka")
	}
	var f float64
	if err := json.Unmarshal(n, &f); err != nil || f != math.Trunc(f) {
		return verdict{}, badOutput("nilai bukan bilangan bulat")
	}
	if f < 0 || f > 100 {
		return verdict{}, badOutput("nilai di luar 0-100")
	}
	flag := strings.TrimSpace(*raw.SebabDicek)
	if !validFlags[flag] {
		return verdict{}, badOutput("sebab_dicek tidak dikenal")
	}
	if *raw.PerluDicek && flag == "" {
		flag = FlagUnsure
	}
	return verdict{Score: int(f), Reason: cut(*raw.Alasan, MaxReasonRunes), Flag: flag}, nil
}

// extractJSON mengambil objek JSON dari teks keluaran: membuang pagar kode
// dan teks di luar kurung kurawal terluar.
func extractJSON(s string) string {
	s = strings.TrimSpace(s)
	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start < 0 || end <= start {
		return ""
	}
	return s[start : end+1]
}
