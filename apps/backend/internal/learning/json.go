package learning

import (
	"encoding/json"
	"fmt"
)

func decodeChapterItems(value []byte, destination *[]ChapterItem) error {
	if err := json.Unmarshal(value, destination); err != nil {
		return fmt.Errorf("decode course chapter items: %w", err)
	}
	if *destination == nil {
		*destination = []ChapterItem{}
	}
	return nil
}
