package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

var (
	ErrEmptyAIResponse   = errors.New("respons dari AI kosong")
	ErrInvalidJSONOutput = errors.New("output AI bukan format JSON yang valid")
	ErrSummaryMissing    = errors.New("konten summary tidak ditemukan dalam output AI")
	ErrAIRateLimited     = errors.New("ai provider rate limit (429)")
	ErrAITimeout         = errors.New("ai provider request timeout")
	ErrAIBadAuth         = errors.New("ai provider authentication failed (invalid api key)")
	// ErrAIProviderUnknown: AI_PROVIDER berisi nilai yang tidak diimplementasikan (mis. salah ketik atau "claude"
	// yang belum ada). Sengaja galat, bukan MockAIService, agar produksi tidak diam-diam membuat ringkasan palsu.
	ErrAIProviderUnknown = errors.New("AI_PROVIDER tidak dikenal; tidak ada ringkasan yang dibuat")
)

// supportedAIProviders adalah nilai AI_PROVIDER yang benar-benar diimplementasikan di NewAIServiceFromEnv.
const supportedAIProviders = "gemini, groq, mock"

// unsupportedAIService menggantikan penyedia yang tidak dikenal: selalu mengembalikan galat yang jelas.
type unsupportedAIService struct{ provider string }

func (u *unsupportedAIService) GenerateMemory(_ context.Context, _ MemoryGenerationInput) (*MemoryGenerationOutput, error) {
	return nil, fmt.Errorf("%w: %q (didukung: %s)", ErrAIProviderUnknown, u.provider, supportedAIProviders)
}

// IsRetryableAIError menentukan apakah error AI layak untuk di-retry.
func IsRetryableAIError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrAIProviderUnknown) {
		return false // salah konfigurasi, mengulang tidak akan membantu
	}
	if errors.Is(err, ErrAIRateLimited) || errors.Is(err, ErrAITimeout) || errors.Is(err, ErrInvalidJSONOutput) || errors.Is(err, ErrEmptyAIResponse) {
		return true
	}
	errStr := strings.ToLower(err.Error())
	if strings.Contains(errStr, "429") || strings.Contains(errStr, "resource_exhausted") || strings.Contains(errStr, "timeout") || strings.Contains(errStr, "503") || strings.Contains(errStr, "502") {
		return true
	}
	return false
}

var jsonBlockRegex = regexp.MustCompile(`(?s)\{.*\}`)

// ParseStructuredOutput mengekstrak, membersihkan, dan memvalidasi JSON output dari respons AI.
func ParseStructuredOutput(rawText string) (*MemoryGenerationOutput, error) {
	cleaned := strings.TrimSpace(rawText)
	if cleaned == "" {
		return nil, ErrEmptyAIResponse
	}

	// 1. Bersihkan markdown code fence jika ada
	if strings.Contains(cleaned, "```") {
		// Hapus awalan ```json atau ``` dan akhiran ```
		re := regexp.MustCompile("(?s)```(?:json)?\\s*(.*?)\\s*```")
		matches := re.FindStringSubmatch(cleaned)
		if len(matches) > 1 {
			cleaned = strings.TrimSpace(matches[1])
		}
	}

	// 2. Jika masih ada teks pendahuluan/penutup di luar kurung kurawal, ambil blok JSON terluar
	if !strings.HasPrefix(cleaned, "{") || !strings.HasSuffix(cleaned, "}") {
		found := jsonBlockRegex.FindString(cleaned)
		if found != "" {
			cleaned = found
		}
	}

	var output MemoryGenerationOutput
	if err := json.Unmarshal([]byte(cleaned), &output); err != nil {
		return nil, fmt.Errorf("%w: %v (raw: %s)", ErrInvalidJSONOutput, err, cleaned)
	}

	// 3. Validasi Kontrak Wajib & batas panjang defensif (MED-17)
	output.Summary.Content = truncateAIRunes(strings.TrimSpace(output.Summary.Content), 4000)
	if output.Summary.Content == "" {
		return nil, ErrSummaryMissing
	}
	output.Summary.Confidence = normalizeConfidence(output.Summary.Confidence)

	// Validasi & Batasi Keputusan (Maksimal 10 keputusan, maks 3 bukti unik/keputusan)
	if len(output.Decisions) > 10 {
		output.Decisions = output.Decisions[:10]
	}
	for i := range output.Decisions {
		output.Decisions[i].Position = i + 1
		output.Decisions[i].Text = truncateAIRunes(strings.TrimSpace(output.Decisions[i].Text), 500)
		output.Decisions[i].Confidence = normalizeConfidence(output.Decisions[i].Confidence)
		seenEv := make(map[string]bool, 3)
		cleanEv := make([]string, 0, 3)
		for _, id := range output.Decisions[i].EvidenceMessageIDs {
			id = strings.TrimSpace(id)
			if id == "" || seenEv[id] {
				continue
			}
			seenEv[id] = true
			cleanEv = append(cleanEv, id)
			if len(cleanEv) >= 3 {
				break
			}
		}
		output.Decisions[i].EvidenceMessageIDs = cleanEv
	}

	// Validasi Journey Lite
	output.JourneyLite.Confidence = normalizeConfidence(output.JourneyLite.Confidence)
	if output.JourneyLite.Skipped {
		output.JourneyLite.Content = nil
		if output.JourneyLite.SkipReason == "" {
			output.JourneyLite.SkipReason = "instant_consensus"
		}
	} else if output.JourneyLite.Content != nil {
		output.JourneyLite.Content.Initially = truncateAIRunes(strings.TrimSpace(output.JourneyLite.Content.Initially), 1500)
		output.JourneyLite.Content.Then = truncateAIRunes(strings.TrimSpace(output.JourneyLite.Content.Then), 1500)
		output.JourneyLite.Content.Finally = truncateAIRunes(strings.TrimSpace(output.JourneyLite.Content.Finally), 1500)

		// Jika ada field konten yang kosong, fallback ke skipped
		if output.JourneyLite.Content.Initially == "" || output.JourneyLite.Content.Finally == "" {
			output.JourneyLite.Skipped = true
			output.JourneyLite.SkipReason = "insufficient_signal"
			output.JourneyLite.Content = nil
		}
	} else {
		output.JourneyLite.Skipped = true
		output.JourneyLite.SkipReason = "insufficient_signal"
	}

	return &output, nil
}

func normalizeConfidence(conf string) string {
	switch strings.ToUpper(strings.TrimSpace(conf)) {
	case store.ConfidenceHigh:
		return store.ConfidenceHigh
	case store.ConfidenceLow:
		return store.ConfidenceLow
	default:
		return store.ConfidenceMedium
	}
}

// -----------------------------------------------------------------------------
// Mock AI Service (Untuk Testing & Fallback)
// -----------------------------------------------------------------------------

// MockAIService menyediakan respons deterministik untuk unit test dan environment tanpa API key.
type MockAIService struct {
	CustomOutput *MemoryGenerationOutput
	ShouldFail   bool
	FailureError error
}

func (m *MockAIService) GenerateMemory(ctx context.Context, input MemoryGenerationInput) (*MemoryGenerationOutput, error) {
	if m.ShouldFail {
		if m.FailureError != nil {
			return nil, m.FailureError
		}
		return nil, errors.New("simulasi AI Provider error 500")
	}

	if m.CustomOutput != nil {
		return m.CustomOutput, nil
	}

	// Default realistic mock generator
	evidenceIDs := []string{}
	for _, msg := range input.Messages {
		if !msg.IsDeleted && len(evidenceIDs) < 2 {
			evidenceIDs = append(evidenceIDs, msg.ID)
		}
	}

	return &MemoryGenerationOutput{
		Summary: AISummaryOutput{
			Content:    fmt.Sprintf("Diskusi di forum '%s' membahas topik perancangan dan keputusan grup '%s' secara intensif dan mendalam.", input.ForumTitle, input.GroupTitle),
			Confidence: store.ConfidenceHigh,
		},
		Decisions: []AIDecisionOutput{
			{
				Position:           1,
				Text:               "Menyetujui implementasi arsitektur Group Memory AI secara bertahap.",
				Confidence:         store.ConfidenceHigh,
				EvidenceMessageIDs: evidenceIDs,
			},
		},
		JourneyLite: AIJourneyLiteOutput{
			Skipped: false,
			Content: &AIJourneyLiteContent{
				Initially: "Awalnya terdapat diskusi mengenai pendekatan summary biasa versus memory permanen.",
				Then:      "Kemudian disepakati pentingnya validasi manusia dan bukti kutipan pesan.",
				Finally:   "Akhirnya dibentuk blueprint implementasi 16 bab spesifikasi teknis.",
			},
			Confidence: store.ConfidenceHigh,
		},
	}, nil
}

// -----------------------------------------------------------------------------
// Gemini / HTTP Provider
// -----------------------------------------------------------------------------

// GeminiProvider memanggil Google Gemini REST API (v1beta).
type GeminiProvider struct {
	apiKey     string
	model      string
	httpClient *http.Client
}

func getAITimeout() time.Duration {
	if v := os.Getenv("AI_TIMEOUT_SECONDS"); v != "" {
		if sec, err := strconv.Atoi(v); err == nil && sec > 0 {
			return time.Duration(sec) * time.Second
		}
	}
	return 45 * time.Second
}

func getAITemperature() float64 {
	if v := os.Getenv("AI_TEMPERATURE"); v != "" {
		if val, err := strconv.ParseFloat(v, 64); err == nil && val >= 0.0 && val <= 2.0 {
			return val
		}
	}
	return 0.2
}

func getGeminiBaseURL() string {
	if v := strings.TrimSpace(os.Getenv("GEMINI_BASE_URL")); v != "" {
		return strings.TrimRight(v, "/")
	}
	return "https://generativelanguage.googleapis.com/v1beta/models"
}

func getGroqBaseURL() string {
	if v := strings.TrimSpace(os.Getenv("GROQ_BASE_URL")); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("AI_BASE_URL")); v != "" {
		return v
	}
	return "https://api.groq.com/openai/v1/chat/completions"
}

// NewGeminiProvider membuat instance GeminiProvider.
func NewGeminiProvider(apiKey string, model string) *GeminiProvider {
	if model == "" {
		model = "gemini-1.5-flash"
	}
	return &GeminiProvider{
		apiKey: apiKey,
		model:  model,
		httpClient: &http.Client{
			Timeout: getAITimeout(),
		},
	}
}

type geminiPart struct {
	Text string `json:"text"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiRequest struct {
	SystemInstruction *geminiContent  `json:"systemInstruction,omitempty"`
	Contents          []geminiContent `json:"contents"`
	GenerationConfig  struct {
		Temperature      float64 `json:"temperature"`
		ResponseMimeType string  `json:"responseMimeType,omitempty"`
	} `json:"generationConfig"`
}

type geminiResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
	Error *struct {
		Message string `json:"message"`
		Code    int    `json:"code"`
	} `json:"error,omitempty"`
}

func truncateAIRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func redactAPIKey(msg, secret string) string {
	if secret == "" {
		return msg
	}
	return strings.ReplaceAll(msg, secret, "[REDACTED]")
}

func (g *GeminiProvider) GenerateMemory(ctx context.Context, input MemoryGenerationInput) (*MemoryGenerationOutput, error) {
	url := fmt.Sprintf("%s/%s:generateContent", getGeminiBaseURL(), g.model)

	userPrompt := BuildUserPrompt(input)

	reqBody := geminiRequest{
		SystemInstruction: &geminiContent{
			Parts: []geminiPart{{Text: SystemPrompt}},
		},
		Contents: []geminiContent{
			{
				Role:  "user",
				Parts: []geminiPart{{Text: userPrompt}},
			},
		},
	}
	reqBody.GenerationConfig.Temperature = getAITemperature()
	reqBody.GenerationConfig.ResponseMimeType = "application/json"

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("gagal marshal gemini request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("gagal membuat http request: %s", redactAPIKey(err.Error(), g.apiKey))
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", g.apiKey)

	resp, err := g.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("gagal memanggil Gemini API: %s", redactAPIKey(err.Error(), g.apiKey))
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, fmt.Errorf("gagal membaca respons Gemini: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		safeBody := redactAPIKey(string(respBytes), g.apiKey)
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
			return nil, fmt.Errorf("%w (status %d): %s", ErrAIRateLimited, resp.StatusCode, safeBody)
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, fmt.Errorf("%w (status %d): %s", ErrAIBadAuth, resp.StatusCode, safeBody)
		}
		return nil, fmt.Errorf("Gemini API error (status %d): %s", resp.StatusCode, safeBody)
	}

	var gResp geminiResponse
	if err := json.Unmarshal(respBytes, &gResp); err != nil {
		return nil, fmt.Errorf("gagal decode response Gemini: %w", err)
	}

	if gResp.Error != nil {
		return nil, fmt.Errorf("Gemini error: %s (code %d)", gResp.Error.Message, gResp.Error.Code)
	}

	if len(gResp.Candidates) == 0 || len(gResp.Candidates[0].Content.Parts) == 0 {
		return nil, ErrEmptyAIResponse
	}

	rawText := gResp.Candidates[0].Content.Parts[0].Text
	return ParseStructuredOutput(rawText)
}

// -----------------------------------------------------------------------------
// Groq / LPU Provider (OpenAI-Compatible API)
// -----------------------------------------------------------------------------

// GroqProvider memanggil Groq Cloud REST API (OpenAI-compatible /v1/chat/completions).
type GroqProvider struct {
	apiKey     string
	model      string
	httpClient *http.Client
}

// NewGroqProvider membuat instance GroqProvider.
func NewGroqProvider(apiKey string, model string) *GroqProvider {
	if model == "" {
		model = "qwen/qwen3.8-27b"
	}
	return &GroqProvider{
		apiKey: apiKey,
		model:  model,
		httpClient: &http.Client{
			Timeout: getAITimeout(),
		},
	}
}

type groqMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type groqResponseFormat struct {
	Type string `json:"type"`
}

type groqRequest struct {
	Model          string              `json:"model"`
	Messages       []groqMessage       `json:"messages"`
	Temperature    float64             `json:"temperature"`
	ResponseFormat *groqResponseFormat `json:"response_format,omitempty"`
}

type groqResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error,omitempty"`
}

func (g *GroqProvider) GenerateMemory(ctx context.Context, input MemoryGenerationInput) (*MemoryGenerationOutput, error) {
	url := getGroqBaseURL()
	userPrompt := BuildUserPrompt(input)

	reqBody := groqRequest{
		Model: g.model,
		Messages: []groqMessage{
			{Role: "system", Content: SystemPrompt},
			{Role: "user", Content: userPrompt},
		},
		Temperature:    getAITemperature(),
		ResponseFormat: &groqResponseFormat{Type: "json_object"},
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("gagal marshal groq request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("gagal membuat http request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+g.apiKey)

	resp, err := g.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("gagal memanggil Groq API: %s", redactAPIKey(err.Error(), g.apiKey))
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, fmt.Errorf("gagal membaca respons Groq: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		safeBody := redactAPIKey(string(respBytes), g.apiKey)
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable {
			return nil, fmt.Errorf("%w (status %d): %s", ErrAIRateLimited, resp.StatusCode, safeBody)
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, fmt.Errorf("%w (status %d): %s", ErrAIBadAuth, resp.StatusCode, safeBody)
		}
		return nil, fmt.Errorf("Groq API error (status %d): %s", resp.StatusCode, safeBody)
	}

	var gResp groqResponse
	if err := json.Unmarshal(respBytes, &gResp); err != nil {
		return nil, fmt.Errorf("gagal decode response Groq: %w", err)
	}

	if gResp.Error != nil {
		return nil, fmt.Errorf("Groq error: %s (type %s)", gResp.Error.Message, gResp.Error.Type)
	}

	if len(gResp.Choices) == 0 || gResp.Choices[0].Message.Content == "" {
		return nil, ErrEmptyAIResponse
	}

	rawText := gResp.Choices[0].Message.Content
	return ParseStructuredOutput(rawText)
}

// NewAIServiceFromEnv menginisialisasi AIService berdasarkan environment variable.
// Mendukung AI_PROVIDER (default "gemini"; opsi yang diimplementasikan: "gemini", "groq", "mock") dan AI_MODEL.
// Nilai lain TIDAK jatuh ke mock: dikembalikan layanan yang selalu galat (ErrAIProviderUnknown) agar salah konfigurasi terlihat.
// Jika API key penyedia yang valid tidak ditemukan, fallback ke MockAIService (deterministik) untuk development/test.
func NewAIServiceFromEnv() AIService {
	provider := strings.ToLower(strings.TrimSpace(os.Getenv("AI_PROVIDER")))
	if provider == "" {
		provider = "gemini"
	}

	apiKey := strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
	if apiKey == "" {
		apiKey = strings.TrimSpace(os.Getenv("AI_API_KEY"))
	}

	model := strings.TrimSpace(os.Getenv("AI_MODEL"))
	if model == "" {
		model = strings.TrimSpace(os.Getenv("GEMINI_MODEL"))
	}
	if model == "" {
		model = "gemini-1.5-flash"
	}

	switch provider {
	case "gemini":
		if apiKey != "" {
			log.Printf("🤖 [AIService] Menggunakan Google Gemini Provider (Model: %s)", model)
			return NewGeminiProvider(apiKey, model)
		}
	case "groq":
		groqKey := strings.TrimSpace(os.Getenv("GROQ_API_KEY"))
		if groqKey == "" {
			groqKey = apiKey
		}
		groqModel := strings.TrimSpace(os.Getenv("GROQ_MODEL"))
		if groqModel == "" {
			groqModel = model
		}
		if groqModel == "" || groqModel == "gemini-1.5-flash" {
			groqModel = "qwen/qwen3.8-27b"
		}
		if groqKey != "" {
			log.Printf("🤖 [AIService] Menggunakan Groq LPU Provider (Model: %s)", groqModel)
			return NewGroqProvider(groqKey, groqModel)
		}
	case "mock":
		log.Printf("🧪 [AIService] Mode eksplisit mock dipilih. Menggunakan MockAIService.")
		return &MockAIService{}
	default:
		log.Printf("❌ [AIService] AI_PROVIDER=%q tidak dikenal (didukung: %s). AI Memory akan GAGAL (bukan memakai mock) sampai env diperbaiki.", provider, supportedAIProviders)
		return &unsupportedAIService{provider: provider}
	}

	log.Printf("⚠️ [AIService] API key untuk provider %q tidak ditemukan. Menggunakan MockAIService (ringkasan tiruan, hanya untuk development/test); di produksi ini berarti env belum lengkap.", provider)
	return &MockAIService{}
}
