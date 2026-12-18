package main

import (
	"fmt"
	"log"
	"os"
)

func main() {
	rubric, err := os.ReadFile("GRADING.md")
	if err != nil {
		log.Fatal(err)
	}

	jsonSchema, err := os.ReadFile("schema.json")
	if err != nil {
		log.Fatal(err)
	}

	answerKey := `4.  104
5. 33.27
6. 22
7. 34`

	prompt := fmt.Sprintf(`You are grading a handwritten math test/homework page.
%s

Here is the answer key/rubric:
%s

Return strictly valid JSON with this structure:
%s`, rubric, answerKey, jsonSchema)

	// lite?
	result, err := gradeMathPage("./scans/foo.jpg", prompt, "gemini-3.5-flash-lite")
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("Grading Result:")
	fmt.Println(result)
}
