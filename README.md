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
