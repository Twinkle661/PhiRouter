package sendvoice

import (
	"fmt"
	"strings"
)

// hints are built-in notes on the markup a speech model understands inside the
// text itself. They are appended to the description of the text argument.
var hints = map[string]string{
	// Eleven v3 and later.
	"elevenlabs": "Direct delivery with audio tags in square brackets, right before the words they affect, e.g. [whispers], [sighs], [laughs softly]. Use sparingly; ellipses add pauses.",
}

// ResolveHint turns the configured hint name into prompt text. "custom" uses
// the given text; an empty name or "none" means no hint.
func ResolveHint(name, custom string) (string, error) {
	custom = strings.TrimSpace(custom)
	if name == "custom" {
		if custom == "" {
			return "", fmt.Errorf("hint custom requires hint_text")
		}
		return custom, nil
	}
	if custom != "" {
		return "", fmt.Errorf("hint_text requires hint: custom")
	}
	if name == "" || name == "none" {
		return "", nil
	}
	hint, ok := hints[name]
	if !ok {
		return "", fmt.Errorf("unknown hint %q (want none, elevenlabs or custom)", name)
	}
	return hint, nil
}
