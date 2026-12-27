package scanner

import (
	"path/filepath"
	"regexp"
	"strings"
)

// Site domain prefixes commonly prepended to filenames by download tools.
var sitePrefixPattern = regexp.MustCompile(`(?i)^[a-z0-9]+\.[a-z]{2,4}@`)

// Suffix tags appended to filenames (quality, censorship, etc.)
var suffixCleanPattern = regexp.MustCompile(`(?i)[-_]+(C|UC|U|HD|FHD|4K|uncensored|censored|leak|leaked)$`)

// 在解析番号前分开紧贴数字或分部字母的版本标记，保留 LTX-123 等合法番号。
var attachedLTX = regexp.MustCompile(`(?i)([0-9][a-z]?)[-_ .]*LTX`)

// 仅把版本标记之后、字母番号之前的下划线按分隔符处理，LTX_123 仍为有效番号。
var leadingLTX = regexp.MustCompile(`(?i)\bLTX_+([a-z])`)

// Ordered by specificity: special formats first, then standard last.
var numberPatterns = []struct {
	re     *regexp.Regexp
	format func(matches []string) string
}{
	// FC2-PPV / FC2PPV / FC2 (numeric ID, 5-7 digits)
	{
		re: regexp.MustCompile(`(?i)\b(?:FC2[-_ ]?(?:PPV[-_ ]?)?|fc2)(\d{5,7})(?:\b|_)`),
		format: func(m []string) string {
			return "FC2-" + m[1]
		},
	},
	// HEYZO
	{
		re:     regexp.MustCompile(`(?i)\b(HEYZO)[-_ ]?(\d{3,6})\b`),
		format: func(m []string) string { return "HEYZO-" + m[2] },
	},
	// Tokyo-Hot
	{
		re:     regexp.MustCompile(`(?i)\b(TOKYO[-_ ]?HOT)[-_ ]?([a-z0-9-]+)\b`),
		format: func(m []string) string { return "TOKYO-HOT-" + strings.ToUpper(m[2]) },
	},
	// 1Pondo (numeric date-based ID)
	{
		re:     regexp.MustCompile(`(?i)\b(1PONDO|1PON)[-_ ]?(\d{6,10}[-_ ]?\d{0,4})\b`),
		format: func(m []string) string { return "1PONDO-" + strings.ReplaceAll(m[2], " ", "") },
	},
	// Caribbeancom
	{
		re:     regexp.MustCompile(`(?i)\b(CARIBBEANCOM|CARIB)[-_ ]?(\d{6,10}[-_ ]?\d{0,4})\b`),
		format: func(m []string) string { return "CARIBBEANCOM-" + strings.ReplaceAll(m[2], " ", "") },
	},
	// These catalog prefixes contain digits. Require a separator to avoid matching unrelated numeric names.
	{
		re:     regexp.MustCompile(`(?i)\b(200GANA|T28)[-_ ](\d{3,5})(?:\b|_)`),
		format: func(m []string) string { return strings.ToUpper(m[1]) + "-" + m[2] },
	},
	// Standard video ID: a single attached A-Z letter is a part marker, not part of the catalog code.
	{
		re: regexp.MustCompile(`(?i)\b([a-z]{2,6})[-_ ]?(\d{2,5})[a-z]?(?:\b|_)`),
		format: func(m []string) string {
			// 只保留番号前缀及数字，A/B 分部由独立的文件序号解析处理。
			return strings.ToUpper(m[1]) + "-" + m[2]
		},
	},
}

// CleanFilename strips site-domain prefixes and quality/censorship suffixes
// from a raw filename (without extension), returning the cleaned base name
// ready for number extraction.
func CleanFilename(rawName string) string {
	name := strings.TrimSuffix(rawName, filepath.Ext(rawName))
	name = strings.TrimSpace(name)

	// Strip site domain prefix: "489155.com@IPZZ-788" → "IPZZ-788"
	name = sitePrefixPattern.ReplaceAllString(name, "")

	// Strip trailing quality/censorship markers: "EBWH-287-C" → "EBWH-287"
	name = suffixCleanPattern.ReplaceAllString(name, "")

	return strings.TrimSpace(name)
}

// ExtractNumber parses a video ID from a filename, excluding attached A-Z part letters.
// It first cleans the filename, then tries each pattern in priority order.
func ExtractNumber(filename string) string {
	cleaned := leadingLTX.ReplaceAllString(CleanFilename(filename), " $1")
	cleaned = attachedLTX.ReplaceAllString(cleaned, "$1 ")
	if cleaned == "" {
		return ""
	}

	for _, p := range numberPatterns {
		matches := p.re.FindStringSubmatch(cleaned)
		if len(matches) > 1 {
			return p.format(matches)
		}
	}

	return ""
}
