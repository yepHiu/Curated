package app

import (
	"context"
	"hash/fnv"
	"sort"
	"time"

	"curated-backend/internal/contracts"
)

// HomepageTopics 先选择题材再选代表影片；仅查询已保存结果，不调用模型。
func (a *App) HomepageTopics(ctx context.Context) ([]contracts.HomepageTopicGroupDTO, error) {
	topics := []contracts.LibraryTopicDTO{}
	for offset := 0; ; offset += 100 {
		page, err := a.store.ListLibraryTopics(ctx, 100, offset)
		if err != nil {
			return nil, err
		}
		topics = append(topics, page...)
		if len(page) < 100 {
			break
		}
	}
	day := time.Now().UTC().Format("2006-01-02")
	policy, err := a.loadHomepageRecommendationFeedbackPolicy(ctx, day)
	if err != nil {
		return nil, err
	}
	// 每天稳定轮换，避免每次进入首页洗牌。
	sort.SliceStable(topics, func(i, j int) bool {
		// 按当天顺序轮换题材。
		return topicDailyRank(day, topics[i].ID) < topicDailyRank(day, topics[j].ID)
	})
	out := []contracts.HomepageTopicGroupDTO{}
	seen := map[string]bool{}
	for _, topic := range topics {
		if topic.Hidden || topic.MovieCount < 2 {
			continue
		}
		movies, err := a.topicRepresentatives(ctx, topic, day, policy, seen)
		if err != nil {
			return nil, err
		}
		if len(movies) < 2 {
			continue
		}
		for _, m := range movies {
			seen[m.ID] = true
		}
		out = append(out, contracts.HomepageTopicGroupDTO{Topic: topic, Movies: movies})
		if len(out) == 3 {
			break
		}
	}
	return out, nil
}

// topicDailyRank 生成稳定排序键，不改变题材归属。
func topicDailyRank(day, id string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(day + ":" + id))
	return h.Sum64()
}

// topicRepresentatives 每次只保留最优六项，反馈和日期排名每部只计算一次。
func (a *App) topicRepresentatives(ctx context.Context, topic contracts.LibraryTopicDTO, day string, policy homepageRecommendationFeedbackPolicy, seen map[string]bool) ([]contracts.MovieListItemDTO, error) {
	const limit = 6
	type candidate struct {
		movie  contracts.MovieListItemDTO
		factor float64
		rank   uint64
	}
	best := make([]candidate, 0, limit+1)
	pageSize := min(1000, max(100, topic.MovieCount))
	for offset := 0; ; offset += pageSize {
		batch, err := a.store.ListMovies(ctx, contracts.ListMoviesRequest{Mode: "library", TopicID: topic.ID, Limit: pageSize, Offset: offset})
		if err != nil {
			return nil, err
		}
		for _, movie := range batch.Items {
			if seen[movie.ID] {
				continue
			}
			factor, _ := policy.factorForMovie(movie)
			if factor == 0 {
				continue
			}
			rank := topicDailyRank(day, movie.ID)
			pos := 0
			for _, item := range best {
				if item.factor > factor || (item.factor == factor && item.rank <= rank) {
					pos++
				}
				if item.movie.ID == movie.ID {
					pos = limit
					break
				}
			}
			if pos == limit {
				continue
			}
			best = append(best, candidate{})
			copy(best[pos+1:], best[pos:])
			best[pos] = candidate{movie, factor, rank}
			best = best[:min(len(best), limit)]
		}
		if offset+len(batch.Items) >= batch.Total || len(batch.Items) == 0 {
			break
		}
	}
	movies := make([]contracts.MovieListItemDTO, 0, len(best))
	for _, item := range best {
		movies = append(movies, item.movie)
	}
	return movies, nil
}
