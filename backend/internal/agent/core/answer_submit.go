package core

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
)

// AnswerSubmission is server-only: it is rendered once, not sent back to the
// model for another free-form retelling of the verified facts.
type AnswerSubmission struct {
	Items                []AnswerItem
	Query                string
	Perspective          string
	SingleRecommendation bool
}

type AnswerItem struct {
	Ref         AnswerRef
	Fields      []string
	ReasonFacts []string
	Renditions  []FieldRendition
}

// FieldRendition is model-authored text attributed to one field of a current detail read.
type FieldRendition struct {
	Field string `json:"field"`
	Kind  string `json:"kind"`
	Text  string `json:"text"`
}

// SubmitAnswerTool 注册终结回答的只读工具，校验引用和字段后交给服务端渲染。
func SubmitAnswerTool() ToolDefinition {
	fields := []string{"code", "title", "summary", "actors", "runtimeMinutes", "tags", "userRating", "metadataRating", "isFavorite", "year", "studio", "releaseDate", "score", "playState", "comment"}
	fieldList := Schema{Type: "array", MaxItems: len(fields), Items: &Schema{Type: "string", Enum: fields}}
	rendition := Schema{Type: "object", Required: []string{"field", "kind", "text"}, Properties: map[string]Schema{
		"field": {Type: "string", Enum: []string{"title", "summary", "tags"}},
		"kind":  {Type: "string", Enum: []string{"translation", "summary", "explanation"}},
		"text":  {Type: "string", MinLength: 1, MaxLength: 4096},
	}}
	item := Schema{Type: "object", Required: []string{"refId"}, Properties: map[string]Schema{
		"refId":      {Type: "string", MinLength: 1, MaxLength: 120},
		"renditions": {Type: "array", MaxItems: 3, Items: &rendition, Description: "AI translation, summary or explanation of visible fields from a current get_movie_detail result. Provide one rendition per source field. Omit absent fields."},
		"fields":     fieldList, "reasonFacts": fieldList,
	}}
	return ToolDefinition{
		Name: SubmitAnswerName, Permission: PermissionRead, Domain: DomainPresent,
		Description: "Show verified movie records when the user asks for specific works, examples, or details. For taste or trend analysis, answer in prose after reading evidence. Identify requested records with this request's answerRefs. Submit this tool ALONE after retrieval. For a request to recommend one movie, set singleRecommendation and put the best match first with relevant reasonFacts. For lists, comparisons or a choice requiring exhaustive search, leave singleRecommendation off. Select 1-6 refIds and available field names; the server fills facts and source labels. Default fields: code,title when available. reasonFacts selects recorded facts, not a claim that user constraints match. Use renditions for requested translations, summaries or explanations. For advice, use perspective to explain your judgment in light of the user’s preferences. Source-page prose and old conversation are not answerRefs.",
		ParamsSchema: Schema{Type: "object", Properties: map[string]Schema{
			"perspective":          {Type: "string", MaxLength: 600, Description: "Optional conversational advice accompanying verified items. Explain the choice or trade-off in your own words. Put concrete movie facts in fields/reasonFacts. Omit identifiers, titles, links and claims of personal experience. Skip for a simple fact or verbatim quote."},
			"items":                {Type: "array", MinItems: 1, MaxItems: PresentMoviesMaxItems, Items: &item},
			"singleRecommendation": {Type: "boolean", Description: "The user wants just one recommendation from available candidates. More candidate pages are optional."},
			"queryRef":             {Type: "string", Enum: []string{"user_input"}, Description: "Instead of items, quote the user's current query as UNVERIFIED. Does not confirm any work exists."},
		}},
		// 消费当前请求的可信记录，拒绝模型自行填入的事实。
		Handler: func(ctx context.Context, call Call) (Result, error) {
			var args struct {
				QueryRef             string `json:"queryRef"`
				Perspective          string `json:"perspective"`
				SingleRecommendation bool   `json:"singleRecommendation"`
				Items                []struct {
					RefID       string           `json:"refId"`
					Fields      []string         `json:"fields"`
					ReasonFacts []string         `json:"reasonFacts"`
					Renditions  []FieldRendition `json:"renditions"`
				} `json:"items"`
			}
			_ = json.Unmarshal(call.Args, &args)
			store := AnswerRefsFromContext(ctx)
			if args.QueryRef != "" {
				if len(args.Items) != 0 || args.Perspective != "" || store.Query() == "" {
					return answerRejected("Use queryRef alone for the current user's unverified query."), nil
				}
				return Result{OK: true, Answer: &AnswerSubmission{Query: store.Query()}, Data: map[string]any{"quotedQuery": true}}, nil
			}
			if len(args.Items) == 0 {
				return answerRejected("Provide items or an unverified queryRef."), nil
			}
			perspective := strings.TrimSpace(args.Perspective)
			if perspective != "" && (ProseNeedsReferences(perspective, store) || HasTextToolEnvelope(perspective)) {
				return answerRejected("Keep perspective to conversational advice. Put movie identifiers and facts in the referenced items."), nil
			}
			submission := &AnswerSubmission{Perspective: perspective, SingleRecommendation: args.SingleRecommendation || IsSingleMovieRequest(store.Query())}
			seen := map[string]bool{}
			for _, item := range args.Items {
				ref, ok := store.Lookup(item.RefID)
				if !ok || seen[item.RefID] {
					return answerRejected("Unknown, duplicate or expired refId; retrieve a current answerRef."), nil
				}
				seen[item.RefID] = true
				if len(item.Fields) == 0 {
					for _, key := range []string{"code", "title"} {
						if _, ok := ref.Fields[key]; ok {
							item.Fields = append(item.Fields, key)
						}
					}
				}
				for _, key := range append(append([]string{}, item.Fields...), item.ReasonFacts...) {
					if _, ok := ref.Fields[key]; !ok {
						return answerRejected("Requested fact is unavailable. Use only field keys listed in answerRefs."), nil
					}
				}
				if !validRenditions(ref, item.Renditions, call.Sanitize) {
					return answerRejected("Use a visible, nonempty title, summary or tags field from a current movie detail read. Omit links, markup and unrelated identifiers."), nil
				}
				submission.Items = append(submission.Items, AnswerItem{Ref: ref, Fields: item.Fields, ReasonFacts: item.ReasonFacts, Renditions: item.Renditions})
			}
			if submission.SingleRecommendation {
				submission.Items = submission.Items[:1]
			}
			return Result{OK: true, Answer: submission, Data: map[string]any{"submitted": true}}, nil
		},
	}
}

// answerRejected 生成不包含模型草稿的固定拒绝结果。
func answerRejected(message string) Result {
	return Result{Error: &ToolError{Code: "AI_ANSWER_REJECTED", Message: message}}
}

func validRenditions(ref AnswerRef, renditions []FieldRendition, privacy string) bool {
	seen := map[string]bool{}
	for _, r := range renditions {
		if ref.Tool != "get_movie_detail" || seen[r.Field] || (privacy == SanitizeMinimal && isTitleLike(r.Field)) {
			return false
		}
		if strings.TrimSpace(r.Text) == "" || ContainsAnswerLink(r.Text) || HasTextToolEnvelope(r.Text) {
			return false
		}
		source, ok := ref.Fields[r.Field]
		if !ok {
			return false
		}
		raw, _ := json.Marshal(source)
		allowed := CatalogCodes(string(raw))
		for _, code := range CatalogCodes(r.Text) {
			if !slices.Contains(allowed, code) {
				return false
			}
		}
		seen[r.Field] = true
	}
	return true
}
