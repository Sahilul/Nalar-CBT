package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

// Cara meminta keluaran JSON pada format Kompatibel OpenAI, dari yang paling
// ketat. Penyedia yang menolak satu cara dicoba dengan cara berikutnya, dan
// cara yang berhasil diingat selama proses berjalan.
const (
	modeSchema int32 = iota
	modeObject
	modeText
)

type openAIGrader struct {
	cfg  Config
	hc   *http.Client
	mode atomic.Int32
}

func newOpenAI(cfg Config, hc *http.Client) *openAIGrader {
	return &openAIGrader{cfg: cfg, hc: hc}
}

type oaPart struct {
	Type     string      `json:"type"`
	Text     string      `json:"text,omitempty"`
	ImageURL *oaImageURL `json:"image_url,omitempty"`
}

type oaImageURL struct {
	URL string `json:"url"`
}

type oaMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

func (g *openAIGrader) Grade(ctx context.Context, req Request) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, g.cfg.Timeout)
	defer cancel()
	start := time.Now()
	parts := []oaPart{{Type: "text", Text: questionBlock(req)}, {Type: "text", Text: answerBlock(req)}}
	for _, img := range req.Images {
		parts = append(parts, oaPart{Type: "image_url", ImageURL: &oaImageURL{
			URL: "data:" + img.MediaType + ";base64," + base64.StdEncoding.EncodeToString(img.Data),
		}})
	}
	messages := []oaMessage{{Role: "system", Content: systemPrompt}, {Role: "user", Content: parts}}

	for {
		mode := g.mode.Load()
		body := map[string]any{"model": g.cfg.Model, "messages": messages, "temperature": 0}
		switch mode {
		case modeSchema:
			body["response_format"] = map[string]any{
				"type":        "json_schema",
				"json_schema": map[string]any{"name": "penilaian", "strict": true, "schema": outputSchema},
			}
		case modeObject:
			body["response_format"] = map[string]any{"type": "json_object"}
		}
		res, err := g.send(ctx, body)
		var e *Error
		if err != nil && mode < modeText && errors.As(err, &e) && (e.Status == 400 || e.Status == 422) {
			// Penyedia mungkin tidak mengenal response_format: coba cara
			// berikutnya. Kalau penolakan karena hal lain, cara terakhir
			// juga ditolak dan kesalahannya dilaporkan.
			g.mode.CompareAndSwap(mode, mode+1)
			continue
		}
		if err != nil {
			return Result{}, err
		}
		res.Duration = time.Since(start)
		return res, nil
	}
}

func (g *openAIGrader) send(ctx context.Context, body map[string]any) (Result, error) {
	buf, err := json.Marshal(body)
	if err != nil {
		return Result{}, err
	}
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, g.cfg.BaseURL+"/chat/completions", bytes.NewReader(buf))
	if err != nil {
		return Result{}, &Error{Kind: KindPermanent, Msg: "alamat API tidak valid"}
	}
	hreq.Header.Set("Content-Type", "application/json")
	if g.cfg.APIKey != "" {
		hreq.Header.Set("Authorization", "Bearer "+g.cfg.APIKey)
	}
	resp, err := g.hc.Do(hreq)
	if err != nil {
		return Result{}, networkError(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return Result{}, networkError(err)
	}
	var out struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
				Refusal string          `json:"refusal"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int64 `json:"prompt_tokens"`
			CompletionTokens int64 `json:"completion_tokens"`
		} `json:"usage"`
		Error json.RawMessage `json:"error"`
	}
	_ = json.Unmarshal(data, &out)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return Result{}, &Error{Kind: kindOfStatus(resp.StatusCode), Status: resp.StatusCode, Msg: statusMsg(resp.StatusCode, errorDetail(out.Error))}
	}
	if len(out.Choices) == 0 {
		return Result{}, badOutput("tidak ada jawaban")
	}
	ch := out.Choices[0]
	if ch.Message.Refusal != "" || ch.FinishReason == "content_filter" {
		return Result{}, &Error{Kind: KindRefused, Msg: "AI menolak menilai"}
	}
	if ch.FinishReason == "length" {
		return Result{}, badOutput("keluaran terpotong")
	}
	v, err := parseVerdict(contentText(ch.Message.Content))
	if err != nil {
		return Result{}, err
	}
	model := out.Model
	if model == "" {
		model = g.cfg.Model
	}
	return Result{
		Score: v.Score, Reason: v.Reason, Flag: v.Flag, Model: model,
		InputTokens: out.Usage.PromptTokens, OutputTokens: out.Usage.CompletionTokens,
	}, nil
}

// contentText mengambil teks dari content berbentuk string atau daftar
// bagian ({type:"text", text:...}).
func contentText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) != nil {
		return ""
	}
	var b strings.Builder
	for _, p := range parts {
		if p.Type == "" || p.Type == "text" || p.Type == "output_text" {
			b.WriteString(p.Text)
		}
	}
	return b.String()
}

// errorDetail mengambil pesan dari {"error": {"message": ...}} atau
// {"error": "..."}.
func errorDetail(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var o struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(raw, &o)
	return o.Message
}
