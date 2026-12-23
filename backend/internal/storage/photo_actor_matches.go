package storage

import (
	"context"
	"encoding/json"
	"unicode/utf8"

	"curated-backend/internal/contracts"
)

// PhotoActorMatches 只用已确认的模特全名查找对应演员。按身份去重，多个演员共享归一化名称时不选取任何一个。
func (s *SQLiteStore) PhotoActorMatches(ctx context.Context, models []contracts.BookCredit) (map[string]string, error) {
	keys := make(map[string]string, len(models))
	for _, model := range models {
		key := NormalizeActorIdentity(model.Name)
		if utf8.RuneCountInString(key) >= 3 {
			keys[model.Name] = key
		}
	}
	if len(keys) == 0 {
		return nil, nil
	}
	raw, err := json.Marshal(keys)
	if err != nil {
		return nil, err
	}
	// 每次详情读取均使用当前主名，演员合并后旧署名通过别名解析，不修改作品资料。
	rows, err := s.db.QueryContext(ctx, `WITH credits AS (SELECT key AS model,value AS normalized FROM json_each(?)),
 matches AS (
   SELECT c.model,a.id,a.name FROM credits c JOIN actors a ON a.normalized_name=c.normalized
   UNION
   SELECT c.model,a.id,a.name FROM credits c JOIN actor_aliases aa ON aa.normalized_alias=c.normalized
   JOIN actors a ON a.id=aa.canonical_actor_id
 ) SELECT model, MIN(name) FROM matches GROUP BY model HAVING COUNT(*)=1`, string(raw))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	matches := make(map[string]string)
	for rows.Next() {
		var model, actor string
		if err := rows.Scan(&model, &actor); err != nil {
			return nil, err
		}
		matches[model] = actor
	}
	return matches, rows.Err()
}
