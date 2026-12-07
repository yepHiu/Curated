package core

import (
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Recognize standalone, unambiguous requests even from models that omit the
// structured selection scope. Compound requests keep their own deliverables.
var singleMovieRequest = regexp.MustCompile(`(?i)^(?:` +
	`(?:请|麻烦)?你?(?:帮我|给我|为我)?(?:推荐|挑选?|选|找)(?:给我)?\s*(?:一|1)\s*部(?:电影|影片|片子)?(?:推荐给我|给我|看看|看)?(?:吧|好吗)?|` +
	`(?:please\s+)?(?:recommend|suggest|pick)(?:\s+(?:me|just))?\s+(?:a|one|1|a single)\s+(?:movie|film)(?:\s+for me)?|` +
	`(?:おすすめの)?(?:映画|作品)を(?:一|1)本(?:だけ)?(?:おすすめして|勧めて|選んで|教えて)(?:ください)?)$`)

func IsSingleMovieRequest(query string) bool {
	query = strings.Trim(strings.TrimSpace(norm.NFKC.String(query)), " .!?。！？")
	return singleMovieRequest.MatchString(query)
}
