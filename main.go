package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
)

func main() {
	grading, err := os.ReadFile("GRADING.md")
	if err != nil {
		log.Fatal(err)
	}

	answerKey := `1) B
2) \sqrt{274} or 16.553
3) Yes by AAS or ASA
4) 60
5) 35.36 (units)
6) Yes.
7) 27 degrees
8) NA
9) B`

	prompt := fmt.Sprintf(`You are grading a handwritten math test/homework page.
%s
Here is the answer key/rubric:
%s`, grading, answerKey)

	fmt.Println("Prompt:")
	fmt.Println(prompt)

	foo := "./scans/foo2.jpg"
	rawJSON, err := gradeMathPage(foo, prompt, "gemini-3.6-flash")
	if err != nil {
		log.Fatal(err)
	}

	// Save annotated image
	annotatedPath := "./scans/foo2_annotated.jpg"
	err = saveAnnotatedImage(foo, annotatedPath, parseGradingResult(rawJSON))

	var result GradingResult
	if err := json.Unmarshal([]byte(rawJSON), &result); err != nil {
		log.Fatal(err)
	}

	pretty, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("Grading Result:")
	fmt.Println(string(pretty))
}
