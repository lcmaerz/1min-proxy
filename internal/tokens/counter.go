package tokens

import (
	"log"
	"sync"

	tiktoken "github.com/pkoukk/tiktoken-go"
)

var (
	cl100kOnce sync.Once
	cl100kEnc  *tiktoken.Tiktoken
)

func initCL100k() {
	enc, err := tiktoken.GetEncoding("cl100k_base")
	if err != nil {
		log.Printf("tokens: cl100k_base encoding unavailable, using heuristic: %v", err)
		return
	}
	cl100kEnc = enc
}

// Count returns an approximate token count for text using the cl100k_base
// encoding (GPT-4 / GPT-3.5 family). If the encoding is unavailable
// (e.g. no network on first run), a character-based heuristic is used.
func Count(text string) int {
	if text == "" {
		return 0
	}
	cl100kOnce.Do(initCL100k)
	if cl100kEnc != nil {
		return len(cl100kEnc.Encode(text, nil, nil))
	}
	return heuristicCount(text)
}

func heuristicCount(text string) int {
	n := (len(text) + 3) / 4
	if n == 0 {
		return 1
	}
	return n
}
