package sluggable_test

import (
	"context"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/crenspire/laravel-go-sluggable"
)

// Post is a test model whose slug is unique per tenant and follows its
// title.
type Post struct {
	ID        int64     `json:"id"`
	TenantID  int64     `json:"tenant_id"`
	Title     string    `json:"title"`
	Slug      string    `json:"slug"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Post) SlugOptions() sluggable.Options {
	return sluggable.Options{From: []string{"title"}, Scope: []string{"tenant_id"}, OnUpdate: true}
}

func (p *Post) Creating(ctx context.Context) error { return sluggable.Creating(ctx, p) }

func (p *Post) Updating(ctx context.Context, values db.Values) error {
	return sluggable.Updating(ctx, p, values)
}

// Author is a test model whose nullable handle is made from two columns,
// with an underscore and a short maximum length, and never changes.
type Author struct {
	ID        int64   `json:"id"`
	FirstName string  `json:"first_name"`
	LastName  string  `json:"last_name"`
	Handle    *string `json:"handle"`
}

func (Author) SlugOptions() sluggable.Options {
	return sluggable.Options{From: []string{"first_name", "last_name"}, To: "handle", Separator: "_", MaxLength: 12}
}

func (a *Author) Creating(ctx context.Context) error { return sluggable.Creating(ctx, a) }

func (a *Author) Updating(ctx context.Context, values db.Values) error {
	return sluggable.Updating(ctx, a, values)
}

func createTables(ctx context.Context) error {
	err := schema.Create(ctx, "posts", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("tenant_id")
		table.String("title")
		table.String("slug")
		table.Timestamps()
		table.Unique("tenant_id", "slug")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "authors", func(table *schema.Blueprint) {
		table.ID()
		table.String("first_name")
		table.String("last_name")
		table.String("handle").Nullable().Unique()
	})
}

func newApp(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}),
		laraveltest.RefreshDatabase,
	}, with...)

	return laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{sluggable.New()},
		Migrations: []db.Migration{
			{Name: "0001_01_01_000000_create_test_tables", Run: createTables},
		},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/posts/{post}", func(r *web.Request) *web.Response {
					post, err := sluggable.FromRoute[Post](r)
					if err != nil {
						return web.Fail(err)
					}

					return web.JSON(post)
				})
			},
		},
	}, with...)
}

func createPost(t testing.TB, ctx context.Context, post Post) Post {
	t.Helper()

	if err := model.Create(ctx, &post); err != nil {
		t.Fatal(err)
	}

	return post
}

func must(t testing.TB, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func equal[T comparable](t testing.TB, got, want T) {
	t.Helper()

	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}
