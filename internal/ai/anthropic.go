package ai

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// anthropicMaxTokens memberi ruang untuk proses berpikir model ditambah
// keluaran JSON yang pendek.
const anthropicMaxTokens = 8192

type anthropicGrader struct {
	cfg    Config
	client anthropic.Client
	// official: alamat api.anthropic.com, tempat fallbacks tersedia.
	official bool
}

func newAnthropic(cfg Config, hc *http.Client) *anthropicGrader {
	opts := []option.RequestOption{
		// Kredensial hanya dari Pengaturan, tidak dari environment server.
		option.WithoutEnvironmentDefaults(),
		option.WithBaseURL(cfg.BaseURL),
		option.WithHTTPClient(hc),
		// Percobaan ulang diatur antrean (1, 5, 15 menit).
		option.WithMaxRetries(0),
	}
	if cfg.APIKey != "" {
		opts = append(opts, option.WithAPIKey(cfg.APIKey))
	}
	official := false
	if u, err := url.Parse(cfg.BaseURL); err == nil {
		official = strings.EqualFold(u.Hostname(), "api.anthropic.com")
	}
	return &anthropicGrader{cfg: cfg, client: anthropic.NewClient(opts...), official: official}
}

func (g *anthropicGrader) Grade(ctx context.Context, req Request) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, g.cfg.Timeout)
	defer cancel()
	start := time.Now()

	// Data soal sama untuk semua siswa pada soal yang sama: ditandai untuk
	// prompt caching (hanya berlaku bila awalannya cukup panjang).
	qb := anthropic.NewBetaTextBlock(questionBlock(req))
	qb.OfText.CacheControl = anthropic.NewBetaCacheControlEphemeralParam()
	blocks := []anthropic.BetaContentBlockParamUnion{qb, anthropic.NewBetaTextBlock(answerBlock(req))}
	for _, img := range req.Images {
		blocks = append(blocks, anthropic.NewBetaImageBlock(anthropic.BetaBase64ImageSourceParam{
			Data:      base64.StdEncoding.EncodeToString(img.Data),
			MediaType: anthropic.BetaBase64ImageSourceMediaType(img.MediaType),
		}))
	}
	params := anthropic.BetaMessageNewParams{
		Model:     g.cfg.Model,
		MaxTokens: anthropicMaxTokens,
		System:    []anthropic.BetaTextBlockParam{{Text: systemPrompt}},
		Messages:  []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(blocks...)},
		OutputConfig: anthropic.BetaOutputConfigParam{
			Format: anthropic.BetaJSONOutputFormatParam{Schema: outputSchema},
		},
	}
	if g.official {
		// Bila model menolak, model cadangan mengambil alih di permintaan
		// yang sama.
		params.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
		params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
	}
	resp, err := g.client.Beta.Messages.New(ctx, params)
	if err != nil {
		var apiErr *anthropic.Error
		if errors.As(err, &apiErr) {
			return Result{}, &Error{Kind: kindOfStatus(apiErr.StatusCode), Status: apiErr.StatusCode, Msg: statusMsg(apiErr.StatusCode, apiErr.Message)}
		}
		return Result{}, networkError(err)
	}
	switch resp.StopReason {
	case anthropic.BetaStopReasonRefusal:
		return Result{}, &Error{Kind: KindRefused, Msg: "AI menolak menilai"}
	case anthropic.BetaStopReasonMaxTokens:
		return Result{}, badOutput("keluaran terpotong")
	}
	var text strings.Builder
	for _, b := range resp.Content {
		if b.Type == "text" {
			text.WriteString(b.Text)
		}
	}
	v, err := parseVerdict(text.String())
	if err != nil {
		return Result{}, err
	}
	model := resp.Model
	if model == "" {
		model = g.cfg.Model
	}
	return Result{
		Score: v.Score, Reason: v.Reason, Flag: v.Flag, Model: model,
		InputTokens:  resp.Usage.InputTokens + resp.Usage.CacheReadInputTokens + resp.Usage.CacheCreationInputTokens,
		OutputTokens: resp.Usage.OutputTokens,
		Duration:     time.Since(start),
	}, nil
}
