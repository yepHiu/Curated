package storage

import (
	"context"
	"database/sql/driver"
	"strings"
	"sync"
	"time"

	"curated-backend/internal/contracts"
	"curated-backend/internal/library/moviecode"
	sqlite "github.com/glebarez/go-sqlite"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// sortCollators isolates mutable collation state across SQLite connections.
var sortCollators = sync.Pool{New: func() any {
	// Match the grid's case-insensitive natural ordering, e.g. ABC-2 before ABC-10.
	return collate.New(language.Und, collate.Loose, collate.Numeric)
}}

// Register the library's deterministic functions before the first SQLite connection opens.
func init() {
	sqlite.MustRegisterDeterministicScalarFunction("curated_movie_series", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		code, _ := args[0].(string)
		return moviecode.Series(code), nil
	})
	sqlite.MustRegisterDeterministicScalarFunction("curated_sort_key", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		// Return an owned key because the driver consumes it after this callback.
		c := sortCollators.Get().(*collate.Collator)
		defer sortCollators.Put(c)
		var buf collate.Buffer
		value, _ := args[0].(string)
		return c.KeyFromString(&buf, strings.TrimSpace(value)), nil
	})
}

// RunSavedView executes the persisted rules, including legacy tab sorts, before pagination.
func (s *SQLiteStore) RunSavedView(ctx context.Context, id string, limit, offset int) (contracts.MoviesPageDTO, error) {
	view, err := s.GetSavedView(ctx, id)
	if err != nil {
		return contracts.MoviesPageDTO{}, err
	}
	f, err := NormalizeSavedViewFilters(view.Filters)
	if err != nil {
		return contracts.MoviesPageDTO{}, err
	}
	req := contracts.ListMoviesRequest{LtxOnly: f.LtxOnly, Mode: f.Mode, Actor: f.Actor, Tag: f.Tag, Studio: f.Studio, Series: f.Series, PlayState: f.PlayState, UserRating: f.UserRating, Unrated: f.Unrated, Resolution: f.Resolution, Year: f.Year, Runtime: f.Runtime, Catalog: f.Catalog}
	if f.AddedWithinDays > 0 {
		req.AddedAfter = time.Now().UTC().AddDate(0, 0, -f.AddedWithinDays).Format(time.RFC3339Nano)
	}
	where, args := buildMovieFilters(req)
	if f.FavoriteOnly {
		where += " AND m.is_favorite=1"
	}
	if f.Query != "" {
		// The grid first resolves a whole actor name in its browse category.
		mode := "library"
		if f.Mode == "fc2" {
			mode = "fc2"
		}
		scope, _ := buildMovieFilters(contracts.ListMoviesRequest{Mode: mode})
		exact := false
		if f.Actor == "" {
			err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM movies m JOIN movie_actors ma ON ma.movie_id=m.id JOIN actors a ON a.id=ma.actor_id `+scope+` AND a.name=? COLLATE NOCASE)`, f.Query).Scan(&exact)
			if err != nil {
				return contracts.MoviesPageDTO{}, err
			}
		}
		if exact {
			where += ` AND EXISTS (SELECT 1 FROM movie_actors ma JOIN actors a ON a.id=ma.actor_id WHERE ma.movie_id=m.id AND a.name=? COLLATE NOCASE)`
		} else {
			where += ` AND instr(lower(coalesce(nullif(trim(m.user_title),''),m.title)||' '||m.code||' '||coalesce(nullif(trim(m.user_studio),''),m.studio)||' '||
   coalesce((SELECT group_concat(a.name,' ' ORDER BY a.name) FROM movie_actors ma JOIN actors a ON a.id=ma.actor_id WHERE ma.movie_id=m.id),'')||' '||
   coalesce((SELECT group_concat(t.name,' ' ORDER BY t.type,t.name) FROM movie_tags mt JOIN tags t ON t.id=mt.tag_id WHERE mt.movie_id=m.id),'')||' '||
   replace(replace(replace(m.code,' ',''),'-',''),'_','')),lower(?))>0`
		}
		args = append(args, f.Query)
	}
	return s.listMoviePage(ctx, where, args, savedViewOrder(f), limit, offset)
}

// savedViewOrder uses fixed SQL expressions and stable ties for every grid sort.
func savedViewOrder(f contracts.SavedViewFiltersV1) string {
	sort := f.Sort
	if sort == "" {
		switch f.Tab {
		case "new":
			sort = "release"
		case "top-rated":
			sort = "rating"
		default:
			if isSeriesOnlySavedViewFilters(f) {
				sort = "code"
			}
		}
	}
	const added = "julianday(m.added_at) DESC,m.added_at DESC,m.created_at DESC,m.id"
	const code = "trim(m.code)='',curated_sort_key(m.code),m.id"
	switch sort {
	case "code":
		return "ORDER BY " + code
	case "studio":
		const studio = "coalesce(nullif(trim(m.user_studio),''),m.studio)"
		return "ORDER BY trim(" + studio + ")='',curated_sort_key(" + studio + ")," + code
	case "actor":
		const actor = "(SELECT min(a.name) FROM movie_actors ma JOIN actors a ON a.id=ma.actor_id WHERE ma.movie_id=m.id)"
		return "ORDER BY " + actor + " IS NULL,curated_sort_key(" + actor + ")," + code
	case "year":
		return "ORDER BY CASE WHEN (" + sqlMovieEffectiveYear + ") BETWEEN 1800 AND 3000 THEN (" + sqlMovieEffectiveYear + ") END DESC," + added
	case "rating":
		return "ORDER BY coalesce(m.user_rating,m.rating) DESC," + added
	case "release":
		return "ORDER BY release_date DESC," + added
	default:
		return "ORDER BY " + added
	}
}
