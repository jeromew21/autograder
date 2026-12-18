package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
)

// Request structs for Gemini REST API
type GeminiRequest struct {
	Contents         []Content         `json:"contents"`
	GenerationConfig *GenerationConfig `json:"generationConfig,omitempty"`
}

type Content struct {
	Parts []Part `json:"parts"`
}

type Part struct {
	Text       string      `json:"text,omitempty"`
	InlineData *InlineData `json:"inline_data,omitempty"`
}

type InlineData struct {
	MimeType string `json:"mime_type"`
	Data     string `json:"data"`
}

type ThinkingConfig struct {
	ThinkingLevel string `json:"thinkingLevel,omitempty"` // "LOW", "MEDIUM", or "HIGH"
}

type GenerationConfig struct {
	ResponseMimeType string          `json:"responseMimeType,omitempty"`
	ResponseSchema   any             `json:"responseSchema,omitempty"`
	Temperature      float64         `json:"temperature"`
	ThinkingConfig   *ThinkingConfig `json:"thinkingConfig,omitempty"`
}

type UsageMetadata struct {
	PromptTokenCount        int `json:"promptTokenCount"`
	CandidatesTokenCount    int `json:"candidatesTokenCount"`
	ThoughtsTokenCount      int `json:"thoughtsTokenCount"`      // Thinking tokens (billed as output)
	CachedContentTokenCount int `json:"cachedContentTokenCount"` // If using context caching
	TotalTokenCount         int `json:"totalTokenCount"`
}

// Response struct to extract the model text
type GeminiResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
	UsageMetadata UsageMetadata `json:"usageMetadata"`
}

type GradingResult struct {
	Problems []Problem `json:"problems"`
}

type Problem struct {
	Number        string `json:"number" desc:"Problem number as written on the page (e.g., \"1\", \"2a\")"`
	Box           []int  `json:"box" desc:"[ymin, xmin, ymax, xmax] normalized 0-1000 covering student's work"`
	StudentAnswer string `json:"student_answer" desc:"Student's final answer; use LaTeX for fractions/exponents if needed"`
	IsCorrect     bool   `json:"is_correct"`
	Score         int    `json:"score"`
	Feedback      string `json:"feedback" desc:"One short sentence on any error or partial credit. Leave empty if correct."`
	LowConfidence bool   `json:"low_confidence" desc:"True if handwriting is messy/ambiguous and needs human review"`
}

func parseGradingResult(jsonStr string) GradingResult {
	var result GradingResult
	err := json.Unmarshal([]byte(jsonStr), &result)
	if err != nil {
		fmt.Printf("Error parsing grading result JSON: %v\n", err)
	}
	return result
}

func schemaFromType(t reflect.Type) map[string]any {
	if t.Kind() == reflect.Ptr {
		t = t.Elem()
	}

	switch t.Kind() {
	case reflect.String:
		return map[string]any{"type": "STRING"}
	case reflect.Bool:
		return map[string]any{"type": "BOOLEAN"}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return map[string]any{"type": "INTEGER"}
	case reflect.Float32, reflect.Float64:
		return map[string]any{"type": "NUMBER"}
	case reflect.Slice, reflect.Array:
		return map[string]any{
			"type":  "ARRAY",
			"items": schemaFromType(t.Elem()),
		}
	case reflect.Struct:
		props := map[string]any{}
		var required []string

		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			jsonTag := f.Tag.Get("json")
			if jsonTag == "-" {
				continue
			}

			name, _, _ := strings.Cut(jsonTag, ",")
			if name == "" {
				name = f.Name
			}

			prop := schemaFromType(f.Type)
			if desc := f.Tag.Get("desc"); desc != "" {
				prop["description"] = desc
			}

			props[name] = prop
			if !strings.Contains(jsonTag, "omitempty") {
				required = append(required, name)
			}
		}

		schema := map[string]any{
			"type":       "OBJECT",
			"properties": props,
		}
		if len(required) > 0 {
			schema["required"] = required
		}
		return schema
	default:
		return map[string]any{"type": "STRING"}
	}
}

func mathGradingConfig() *GenerationConfig {
	return &GenerationConfig{
		ResponseMimeType: "application/json",
		ResponseSchema:   schemaFromType(reflect.TypeOf(GradingResult{})),
		Temperature:      0.0,
		ThinkingConfig:   &ThinkingConfig{ThinkingLevel: "LOW"},
	}
}

func gradeMathPage(imagePath, prompt, model string) (string, error) {
	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		return "", fmt.Errorf("GEMINI_API_KEY environment variable not set")
	}

	imgBytes, err := os.ReadFile(imagePath)
	if err != nil {
		return "", fmt.Errorf("read image: %w", err)
	}
	encoded := base64.StdEncoding.EncodeToString(imgBytes)

	reqBody := GeminiRequest{
		Contents: []Content{
			{
				Parts: []Part{
					{Text: prompt},
					{
						InlineData: &InlineData{
							MimeType: "image/jpeg", // or "image/png"
							Data:     encoded,
						},
					},
				},
			},
		},
		GenerationConfig: mathGradingConfig(),
	}

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}

	url := fmt.Sprintf(
		"https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s",
		model, apiKey,
	)

	resp, err := http.Post(url, "application/json", bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("http post: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("API error (%d): %s", resp.StatusCode, string(body))
	}

	var parsed GeminiResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("unmarshal response: %w", err)
	}
	if len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("empty response from model")
	}
	u := parsed.UsageMetadata
	fmt.Printf(
		"Tokens — in: %d | out: %d | thinking: %d | total: %d\n",
		u.PromptTokenCount,
		u.CandidatesTokenCount,
		u.ThoughtsTokenCount,
		u.TotalTokenCount,
	)

	return parsed.Candidates[0].Content.Parts[0].Text, nil
}

// Simple test function to call the Gemini API with a prompt
//
// Validates that the GEMINI_API_KEY environment variable is set and returns the model's response.
func llmHello(model string) (string, error) {
	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		return "", fmt.Errorf("GEMINI_API_KEY environment variable not set")
	}

	reqBody := GeminiRequest{
		Contents: []Content{
			{Parts: []Part{{Text: "Say hello in one short sentence."}}},
		},
	}

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}

	url := fmt.Sprintf(
		"https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s",
		model, apiKey,
	)

	resp, err := http.Post(url, "application/json", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("API error (%d): %s", resp.StatusCode, string(body))
	}

	var parsed GeminiResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("empty response from model")
	}

	return parsed.Candidates[0].Content.Parts[0].Text, nil
}
