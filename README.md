# AI generated scanner api usage

```go
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

const device = "fujitsu:fi-8170:YOUR_SERIAL" // Check via `scanimage -L`

func scanBatch(outDir string) ([]string, error) {
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return nil, err
	}

	batchPattern := filepath.Join(outDir, "page_%03d.png")
	cmd := exec.Command("scanimage",
		"--device-name="+device,
		"--source=ADF Duplex",
		"--resolution=300",
		"--mode=Color",
		"--format=png",
		"--batch="+batchPattern,
	)
	out, err := cmd.CombinedOutput()

	pages, _ := filepath.Glob(filepath.Join(outDir, "page_*.png"))
	if len(pages) == 0 && err != nil {
		return nil, fmt.Errorf("scan failed: %v\n%s", err, string(out))
	}
	return pages, nil
}

func main() {
	pages, err := scanBatch("./scans")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	for _, p := range pages {
		// In production: spawn a goroutine per page to POST raw PNG bytes
		// directly to your Vision LLM API endpoint.
		fmt.Printf("Scanned and queued for Vision LLM: %s\n", p)
	}
}
```

# Example talking to endpoint
```go
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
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

type GenerationConfig struct {
	ResponseMimeType string `json:"responseMimeType,omitempty"`
	Temperature      float64 `json:"temperature,omitempty"`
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
}

func gradeMathPage(imagePath, answerKey, model string) (string, error) {
	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		return "", fmt.Errorf("GEMINI_API_KEY environment variable not set")
	}

	imgBytes, err := os.ReadFile(imagePath)
	if err != nil {
		return "", fmt.Errorf("read image: %w", err)
	}
	encoded := base64.StdEncoding.EncodeToString(imgBytes)

	prompt := fmt.Sprintf(`You are grading a handwritten math test/homework page.
Compare the student's work and final answer against this answer key:
%s

Return strictly valid JSON with this structure:
{
  "student_name": "string or null",
  "problems": [
    {
      "number": "1",
      "student_answer": "string",
      "is_correct": true,
      "score": 10,
      "max_score": 10,
      "feedback": "Brief note on any error or partial credit",
      "low_confidence": false
    }
  ]
}`, answerKey)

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
		GenerationConfig: &GenerationConfig{
			ResponseMimeType: "application/json",
			Temperature:      0.0, // Keep grading deterministic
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

	return parsed.Candidates[0].Content.Parts[0].Text, nil
}

func main() {
	answerKey := "1) x = 4 (10 pts)\n2) 3x^2 + 2 (10 pts)"
	// Start with a fast/cheap model; swap to a stronger one if low_confidence is true
	result, err := gradeMathPage("./scans/page_001.jpg", answerKey, "gemini-2.5-flash")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(result)
}
```

