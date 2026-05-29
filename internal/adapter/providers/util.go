package providers

import (
	"regexp"
	"strings"
)

func matchAny(output string, patterns []string) bool {
	lower := strings.ToLower(output)
	for _, p := range patterns {
		re, err := regexp.Compile("(?i)" + p)
		if err != nil {
			continue
		}
		if re.MatchString(lower) {
			return true
		}
	}
	return false
}

func defaultPatterns(override, fallback []string) []string {
	if len(override) > 0 {
		return override
	}
	return fallback
}
