package sluggable_test

import (
	"errors"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/model"

	"github.com/crenspire/laravel-go-sluggable"
)

func TestCreatingMakesAUniqueSlugFromTheTitle(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()

	first := createPost(t, ctx, Post{TenantID: 1, Title: "Hello World!"})
	second := createPost(t, ctx, Post{TenantID: 1, Title: "Hello, world"})
	third := createPost(t, ctx, Post{TenantID: 1, Title: "hello world"})

	equal(t, first.Slug, "hello-world")
	equal(t, second.Slug, "hello-world-2")
	equal(t, third.Slug, "hello-world-3")
	client.AssertDatabaseHas("posts", map[string]any{"id": third.ID, "slug": "hello-world-3"})
}

func TestUniquenessIsScopedByTheScopeColumns(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()

	acme := createPost(t, ctx, Post{TenantID: 1, Title: "Pricing"})
	globex := createPost(t, ctx, Post{TenantID: 2, Title: "Pricing"})

	equal(t, acme.Slug, "pricing")
	equal(t, globex.Slug, "pricing")
}

func TestASlugSetByHandIsKeptAndMadeUnique(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()

	custom := createPost(t, ctx, Post{TenantID: 1, Title: "Anything", Slug: "launch"})
	again := createPost(t, ctx, Post{TenantID: 1, Title: "Something else", Slug: "launch"})

	equal(t, custom.Slug, "launch")
	equal(t, again.Slug, "launch-2")
}

func TestUpdatingTheTitleRegeneratesTheSlug(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	createPost(t, ctx, Post{TenantID: 1, Title: "Taken"})
	post := createPost(t, ctx, Post{TenantID: 1, Title: "Draft"})

	must(t, model.Update(ctx, &post, db.Values{"title": "Taken"}))
	equal(t, post.Slug, "taken-2")

	// Punctuation alone doesn't change the slug's words, so it stays.
	must(t, model.Update(ctx, &post, db.Values{"title": "Taken!"}))
	equal(t, post.Slug, "taken-2")

	// A slug written by hand wins over the title, and is made unique.
	must(t, model.Update(ctx, &post, db.Values{"slug": "custom"}))
	equal(t, post.Slug, "custom")
	other := createPost(t, ctx, Post{TenantID: 1, Title: "Other"})
	must(t, model.Update(ctx, &other, db.Values{"slug": "custom"}))
	equal(t, other.Slug, "custom-2")
}

func TestSaveKeepsAMatchingSlug(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	post := createPost(t, ctx, Post{TenantID: 1, Title: "Release notes"})

	post.Title = "Release notes"
	must(t, model.Save(ctx, &post))
	equal(t, post.Slug, "release-notes")

	post.Title = "Changelog"
	must(t, model.Save(ctx, &post))
	equal(t, post.Slug, "changelog")
}

func TestSeveralColumnsASeparatorAMaximumLengthAndASCII(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()

	first := Author{FirstName: "Zoë", LastName: "Ångström"}
	must(t, model.Create(ctx, &first))
	second := Author{FirstName: "Zoe", LastName: "Angstrom"}
	must(t, model.Create(ctx, &second))

	equal(t, *first.Handle, "zoe_angstrom")
	equal(t, *second.Handle, "zoe_angstr_2")

	// Author doesn't regenerate on update.
	must(t, model.Update(ctx, &first, db.Values{"last_name": "Lovelace"}))
	equal(t, *first.Handle, "zoe_angstrom")
}

func TestScriptsWithoutAnASCIIFormKeepTheirLetters(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()

	post := createPost(t, ctx, Post{TenantID: 1, Title: "नमस्ते दुनिया"})

	if post.Slug == "" || strings.Contains(post.Slug, " ") {
		t.Fatalf("got slug %q", post.Slug)
	}
}

func TestATitleWithoutWordsIsAnError(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()

	err := model.Create(ctx, &Post{TenantID: 1, Title: "!!!"})

	var empty *sluggable.EmptySlugError
	if !errors.As(err, &empty) {
		t.Fatalf("got %v, want an EmptySlugError", err)
	}
	equal(t, empty.StatusCode(), 422)
}

func TestFindingBySlug(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	post := createPost(t, ctx, Post{TenantID: 1, Title: "Find me"})

	found, err := sluggable.FindBySlug[Post](ctx, "find-me")
	must(t, err)
	equal(t, found.ID, post.ID)

	_, err = sluggable.FindBySlug[Post](ctx, "missing")
	if !db.IsNotFound(err) {
		t.Fatalf("got %v, want not found", err)
	}

	client.Get("/posts/find-me").AssertOK().AssertJSONPath("id", post.ID)
	client.Get("/posts/missing").AssertNotFound()
}

func TestRegisterRejectsAnInvalidConfig(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{sluggable.New(func(cfg *sluggable.Config) {
			cfg.MaxLength = 3
		})},
	})
	if err == nil || !strings.Contains(err.Error(), "SLUGGABLE_MAX_LENGTH") {
		t.Fatalf("got %v, want an error about SLUGGABLE_MAX_LENGTH", err)
	}
}
