# Sluggable

<!-- crenspire:header -->
[![Go Reference](https://pkg.go.dev/badge/github.com/crenspire/laravel-go-sluggable.svg)](https://pkg.go.dev/github.com/crenspire/laravel-go-sluggable) ![Laravel Go 0.4](https://img.shields.io/badge/Laravel%20Go-0.4-ff2d20) ![Go 1.27+](https://img.shields.io/badge/go-1.27%2B-00add8) [![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Also available for Laravel Rust: [crenspire/laravel-rust-sluggable](https://github.com/crenspire/laravel-rust-sluggable).

<!-- crenspire:docs -->
**Documentation:** [crenspire.github.io/laravel-go-sluggable](https://crenspire.github.io/laravel-go-sluggable/)

Unique URL slugs for [Laravel Go](https://laravel.com/go) models, in the spirit of `spatie/laravel-sluggable`.

> [!NOTE]
> Laravel Go is in beta (0.x). This package targets `go.laravel.com` v0.4 and may need changes when the framework releases breaking changes.

- [Installation](#installation)
- [Configuration](#configuration)
- [Making a model sluggable](#making-a-model-sluggable)
- [Options](#options)
- [Updating slugs](#updating-slugs)
- [Finding models by slug](#finding-models-by-slug)
- [Testing](#testing)
- [Roadmap](#roadmap)

## Installation

```shell
go get github.com/crenspire/laravel-go-sluggable
```

List the package in `bootstrap/app.go`:

```go
import "github.com/crenspire/laravel-go-sluggable"

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{sluggable.New()},
		// ...
	}
}
```

The package has no tables of its own. Add a `slug` column to each sluggable model's table, with a unique index on it (or on the scope columns and the slug) so two concurrent inserts can never store the same slug:

```go
table.String("slug").Unique()
// or, when slugs are unique per tenant:
table.Unique("tenant_id", "slug")
```

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `SLUGGABLE_COLUMN` | `slug` | The column that holds the slug. |
| `SLUGGABLE_SEPARATOR` | `-` | Joins the slug's words and its `-2` suffix. |
| `SLUGGABLE_MAX_LENGTH` | `250` | Most characters in a slug, suffix included. `0` means no limit. |
| `SLUGGABLE_ASCII` | `true` | Transliterate with `str.ASCII`, so `Café Straße` becomes `cafe-strasse`. |

These are defaults for every model; a model's `Options` override them. You may also change them in code:

```go
sluggable.New(func(cfg *sluggable.Config) {
	cfg.MaxLength = 80
})
```

## Making a model sluggable

Give the model a `SlugOptions` method, and call the package from its `Creating` and `Updating` [hooks](https://laravel.com/go/docs/models#hooks):

```go
// models/post.go
type Post struct {
	model.Model

	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Slug      string    `json:"slug"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Post) SlugOptions() sluggable.Options {
	return sluggable.Options{From: []string{"title"}}
}

func (p *Post) Creating(ctx context.Context) error {
	return sluggable.Creating(ctx, p)
}

func (p *Post) Updating(ctx context.Context, values db.Values) error {
	return sluggable.Updating(ctx, p, values)
}
```

Every `model.Create` now fills the slug. A second post titled "Hello World" gets `hello-world-2`, a third `hello-world-3`:

```go
post := models.Post{Title: "Hello World"}
err := model.Create(r, &post) // post.Slug == "hello-world"
```

A slug you set yourself is kept, and made unique the same way. Hooks don't run for `model.InsertMany`, `model.Upsert`, or query updates, so those writes must set the slug themselves.

If the title has no letters or digits at all (`"!!!"`), the create fails with a `*sluggable.EmptySlugError`, which `web.Fail` turns into a `422`. Validate the title with `rule.Required` to catch this earlier.

## Options

```go
func (Post) SlugOptions() sluggable.Options {
	return sluggable.Options{
		From:      []string{"first_name", "last_name"}, // joined with spaces: taylor-otwell
		To:        "handle",                            // the slug column, default SLUGGABLE_COLUMN
		Separator: "_",
		MaxLength: 60,                                  // -1 for no limit
		Scope:     []string{"tenant_id"},               // unique per tenant
		OnUpdate:  true,                                // follow the title on update
	}
}
```

| Option | Meaning |
| --- | --- |
| `From` | Columns the slug is made from. |
| `To` | Column that holds the slug (`string` or `*string` field). |
| `Separator`, `MaxLength`, `ASCII` | Override the configuration for this model. |
| `Scope` | Columns whose values scope uniqueness. A `NULL` scope value only collides with other `NULL`s. |
| `OnUpdate` | Regenerate the slug on update when it no longer matches `From`. |
| `PreventOverwrite` | Keep an existing slug exactly as it is, without the uniqueness check. |
| `AllowDuplicates` | Skip the uniqueness check. |
| `SuffixStart` | First suffix number, `2` by default. |
| `Generate` | `func(text, separator string) string` replacing `str.SlugWith`, for example to transliterate a language `str.ASCII` doesn't cover. |

`str.ASCII` covers Latin, Greek, and Cyrillic. Text it can't transliterate, such as Hindi, keeps its own letters (`str.SlugWith` keeps Unicode letters), so a Devanagari title still gets a readable slug. Pass `Generate` if you need a romanized one.

## Updating slugs

By default a slug never changes after the create, since links to it may already be shared. With `OnUpdate: true`:

- `model.Update(r, &post, db.Values{"title": "New title"})` regenerates the slug when the new title gives different words. A change that only touches punctuation keeps the slug.
- `model.Update(r, &post, db.Values{"slug": "my-own"})` keeps your slug, made unique.
- `model.Save` writes every column from the struct, so the package can't tell a slug you edited on the struct from one it should replace: a saved slug that no longer matches the title is regenerated. Use `model.Update` to change a slug by hand, or turn on `PreventOverwrite`.

To backfill slugs for rows that existed before the model became sluggable, call `sluggable.Regenerate(ctx, &post)` for each.

## Finding models by slug

```go
post, err := sluggable.FindBySlug[models.Post](r, "hello-world")

post, err = sluggable.FindBySlugWhere(r, "hello-world", func(q *model.Builder[models.Post]) *model.Builder[models.Post] {
	return q.WhereEq("tenant_id", tenant.ID)
})
```

Both return `*db.NotFoundError` (a `404`) when no row matches. In a handler, `sluggable.FromRoute` reads the slug from the route parameter named after the model:

```go
route.Get("/posts/{post}", posts.Show)

func Show(r *web.Request) *web.Response {
	post, err := sluggable.FromRoute[models.Post](r) // or FromRoute[models.Post](r, "article")
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(post)
}
```

The framework can do the same on its own: name the column in the route (`/posts/{post:slug}`) and call `model.FromRoute`, or give the model `func (Post) RouteKeyName() string { return "slug" }` so every route and every `urls.Route(ctx, "posts.show", &post)` uses the slug.

## Testing

```shell
go test ./...
```

The tests use an in-memory SQLite database, so they need no services.

## Roadmap

- A `sluggable:regenerate` command to backfill a model's slugs
- Keeping a history of old slugs and redirecting them
- Per-language transliteration tables beyond `str.ASCII`

## More packages

This package is one of crenspire's community packages for Laravel Go. See them all at [github.com/crenspire](https://github.com/crenspire).

## License

MIT
