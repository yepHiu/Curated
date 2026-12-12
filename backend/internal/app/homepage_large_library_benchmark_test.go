package app

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"curated-backend/internal/contracts"
	"curated-backend/internal/storage"
)

// newHomepageBenchmarkApp 只在临时库造数，按入库时间递增，每部影片属于一个题材。
func newHomepageBenchmarkApp(b testing.TB, movies, topics int) *App {
	b.Helper()
	path := filepath.Join(b.TempDir(), "home.db")
	store, err := storage.NewSQLiteStore(path)
	if err != nil {
		b.Fatal(err)
	}
	// 子基准共享同一份只读样本，全部结束后再关闭。
	b.Cleanup(func() { _ = store.Close() })
	if err := store.Migrate(b.Context()); err != nil {
		b.Fatal(err)
	}
	// 用独立连接批量写入样本，避免将扫描器和刮削流程计入读取成本。
	db, err := sql.Open("sqlite", path)
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`WITH RECURSIVE x(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM x WHERE i<?)
		INSERT INTO movies(id,title,code,studio,summary,added_at,location,resolution,year)
		SELECT printf('m%06d',i),'Movie '||i,'TEST-'||i,'Studio',printf('%0256d',i),
		strftime('%Y-%m-%dT%H:%M:%SZ','2025-01-01','+'||i||' seconds'),'/movies/'||i,'1080p',2025 FROM x`, movies); err != nil {
		b.Fatal(err)
	}
	if _, err := db.Exec(`WITH RECURSIVE y(i) AS (SELECT 0 UNION ALL SELECT i+1 FROM y WHERE i+1<?)
		INSERT INTO tags(name,type) SELECT 'T'||i,'user' FROM y`, topics); err != nil {
		b.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO library_topics(id,tag_id) SELECT name,id FROM tags WHERE type='user'`); err != nil {
		b.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO movie_tags(movie_id,tag_id)
		SELECT m.id,t.id FROM movies m JOIN tags t ON t.type='user' AND t.name='T'||(m.rowid%?)`, topics); err != nil {
		b.Fatal(err)
	}
	return &App{store: store}
}

// benchmarkMoviePages 模拟 Web 顺序拉取活动库，只计存储层与 JSON 编码，不含海报探测和网络。
func benchmarkMoviePages(b *testing.B, app *App, movies int) {
	b.Helper()
	const limit = 500
	ctx := b.Context()
	var size int
	for b.Loop() {
		size = 0
		for offset := 0; offset < movies; offset += limit {
			page, err := app.store.ListMovies(ctx, contracts.ListMoviesRequest{Limit: limit, Offset: offset})
			if err != nil {
				b.Fatal(err)
			}
			if page.Total != movies || len(page.Items) != min(limit, movies-offset) {
				b.Fatalf("offset %d: total=%d items=%d", offset, page.Total, len(page.Items))
			}
			data, err := json.Marshal(page)
			if err != nil {
				b.Fatal(err)
			}
			size += len(data)
		}
	}
	b.ReportMetric(float64(size), "json-bytes/op")
}

// BenchmarkHomepageLargeLibrary 对照相同规模下少量大题材和大量小题材的首页读取成本。
func BenchmarkHomepageLargeLibrary(b *testing.B) {
	for _, sample := range []struct{ movies, topics int }{{1000, 3}, {10000, 3}, {10000, 100}} {
		name := fmt.Sprintf("movies=%d/topics=%d", sample.movies, sample.topics)
		// 每个规模使用独立的完整迁移库。
		b.Run(name, func(b *testing.B) {
			app := newHomepageBenchmarkApp(b, sample.movies, sample.topics)
			// 列表拉取和首页题材是两项独立工作，分别计时。
			b.Run("MoviePages", func(b *testing.B) {
				benchmarkMoviePages(b, app, sample.movies)
			})
			// 校验实际输出，避免因样本为空而低估开销。
			b.Run("HomepageTopics", func(b *testing.B) {
				ctx := b.Context()
				for b.Loop() {
					groups, err := app.HomepageTopics(ctx)
					if err != nil {
						b.Fatal(err)
					}
					if len(groups) != 3 {
						b.Fatalf("got %d topic groups, want 3", len(groups))
					}
					for _, group := range groups {
						if len(group.Movies) != 6 {
							b.Fatalf("got %d movies, want 6", len(group.Movies))
						}
					}
				}
			})
		})
	}
}
