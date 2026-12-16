// Package sluggable gives Laravel Go models a unique URL slug generated from
// one or more of their columns, in the spirit of spatie/laravel-sluggable.
//
// A model opts in by describing its slug and calling the package from its
// Creating and Updating hooks:
//
//	func (Post) SlugOptions() sluggable.Options {
//		return sluggable.Options{From: []string{"title"}}
//	}
//
//	func (p *Post) Creating(ctx context.Context) error {
//		return sluggable.Creating(ctx, p)
//	}
//
//	func (p *Post) Updating(ctx context.Context, values db.Values) error {
//		return sluggable.Updating(ctx, p, values)
//	}
//
// Install it by listing it in laravel.Options.Packages:
//
//	Packages: []laravel.Package{sluggable.New()},
package sluggable

import (
	"context"
	"fmt"

	laravel "go.laravel.com"
)

// Config is the package's settings. They are the defaults for every model;
// a model's Options override them.
type Config struct {
	// Column is the column that holds the slug. SLUGGABLE_COLUMN sets it, and
	// it is slug unless set.
	Column string
	// Separator joins the words of a slug. SLUGGABLE_SEPARATOR sets it, and it
	// is - unless set.
	Separator string
	// MaxLength is the most characters (not bytes) a slug may have, including
	// its -2 suffix. SLUGGABLE_MAX_LENGTH sets it, and it is 250 unless set.
	// Zero means no limit.
	MaxLength int
	// ASCII transliterates slugs to ASCII with str.ASCII, so "Café Straße"
	// becomes cafe-strasse. Text that has no ASCII form, such as Devanagari,
	// keeps its own letters. SLUGGABLE_ASCII sets it, and it is on unless set.
	ASCII bool
}

// Slugs is the package. Install it with laravel.Options.Packages.
type Slugs struct {
	configure []func(cfg *Config)
	cfg       Config
}

// New returns the package. Each configure function changes the settings that
// the package read from the environment:
//
//	sluggable.New(func(cfg *sluggable.Config) {
//		cfg.MaxLength = 80
//	})
func New(configure ...func(cfg *Config)) *Slugs {
	return &Slugs{configure: configure}
}

// Register installs the package in an application.
func (s *Slugs) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		Column:    env.String("SLUGGABLE_COLUMN", "slug"),
		Separator: env.String("SLUGGABLE_SEPARATOR", "-"),
		MaxLength: env.Int("SLUGGABLE_MAX_LENGTH", 250),
		ASCII:     env.Bool("SLUGGABLE_ASCII", true),
	}
	for _, change := range s.configure {
		change(&cfg)
	}

	switch {
	case cfg.Column == "":
		return fmt.Errorf("sluggable: the slug column is empty: set SLUGGABLE_COLUMN or leave it unset for slug")
	case cfg.Separator == "":
		return fmt.Errorf("sluggable: the separator is empty: set SLUGGABLE_SEPARATOR to a character such as - or _")
	case cfg.MaxLength < 0:
		return fmt.Errorf("sluggable: the maximum length %d is negative: set SLUGGABLE_MAX_LENGTH to 0 for no limit", cfg.MaxLength)
	case cfg.MaxLength > 0 && cfg.MaxLength < 8:
		return fmt.Errorf("sluggable: the maximum length %d leaves no room for a -2 suffix: set SLUGGABLE_MAX_LENGTH to 8 or more", cfg.MaxLength)
	}
	s.cfg = cfg

	app.Services(s)

	return nil
}

// Config returns the settings the package registered with.
func (s *Slugs) Config() Config {
	return s.cfg
}

// From returns the Slugs that ctx's application installed. It panics if the
// application didn't list the package in laravel.Options.Packages.
func From(ctx context.Context) *Slugs {
	return laravel.ServicesOf[*Slugs](ctx)
}
