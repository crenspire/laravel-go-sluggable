package sluggable

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	"go.laravel.com/str"
)

// Options describes one model's slug. A model returns them from a
// SlugOptions method, on a value or pointer receiver:
//
//	func (Post) SlugOptions() sluggable.Options {
//		return sluggable.Options{
//			From:     []string{"title"},
//			Scope:    []string{"tenant_id"},
//			OnUpdate: true,
//		}
//	}
//
// Zero fields take the package's Config.
type Options struct {
	// From names the columns the slug is made from, in order. Their values
	// are joined with spaces before slugging, so From{"first_name",
	// "last_name"} gives taylor-otwell. From is required unless Generate
	// reads the model itself.
	From []string
	// To names the column that holds the slug. Empty means Config.Column.
	To string
	// Separator joins the slug's words and its -2 suffix. Empty means
	// Config.Separator.
	Separator string
	// MaxLength is the most characters the slug may have, suffix included.
	// Zero means Config.MaxLength, and a negative number means no limit.
	MaxLength int
	// ASCII overrides Config.ASCII for this model when it isn't nil.
	ASCII *bool
	// Scope names columns whose values scope uniqueness, such as tenant_id:
	// two rows with different tenants may share a slug.
	Scope []string
	// OnUpdate regenerates the slug when an update changes the From columns
	// so the stored slug no longer matches them. Slugs that are part of
	// public URLs usually shouldn't change, so it is off by default.
	OnUpdate bool
	// PreventOverwrite keeps a slug that is already set, by hand on create
	// or stored on update, exactly as it is, without the uniqueness check.
	PreventOverwrite bool
	// AllowDuplicates skips the uniqueness check, so two rows may share a
	// slug.
	AllowDuplicates bool
	// SuffixStart is the first number appended to a slug that is taken. Zero
	// means 2, so the second "Hello" is hello-2, then hello-3.
	SuffixStart int
	// Generate replaces the framework's str.SlugWith, for example to
	// transliterate a language that str.ASCII doesn't cover. It receives the
	// joined From text and the separator, and its result is still truncated
	// and made unique.
	Generate func(text, separator string) string
}

// slugger is a model that describes its slug.
type slugger interface {
	SlugOptions() Options
}

// resolved is a model's Options with the package's defaults applied.
type resolved struct {
	Options
	ascii bool
}

// optionsOf returns m's Options with cfg's defaults applied, or an error
// naming the method M lacks.
func optionsOf[M any](ctx context.Context, m *M) (resolved, error) {
	s, ok := any(m).(slugger)
	if !ok {
		return resolved{}, fmt.Errorf(
			"sluggable: %s has no SlugOptions method: add func (%[1]s) SlugOptions() sluggable.Options",
			reflect.TypeFor[M]().Name(),
		)
	}
	o := s.SlugOptions()
	cfg := From(ctx).Config()
	r := resolved{Options: o, ascii: cfg.ASCII}
	if r.To == "" {
		r.To = cfg.Column
	}
	if r.Separator == "" {
		r.Separator = cfg.Separator
	}
	switch {
	case r.MaxLength == 0:
		r.MaxLength = cfg.MaxLength
	case r.MaxLength < 0:
		r.MaxLength = 0
	}
	if r.ASCII != nil {
		r.ascii = *r.ASCII
	}
	if r.SuffixStart <= 0 {
		r.SuffixStart = 2
	}
	if len(r.From) == 0 && r.Generate == nil {
		return r, fmt.Errorf("sluggable: %s's SlugOptions name no From columns to make the slug from", reflect.TypeFor[M]().Name())
	}

	return r, nil
}

// slugify turns the source text into a slug that fits MaxLength with room
// left for nothing; unique trims it further when it needs a suffix.
func (o resolved) slugify(text string) string {
	var slug string
	switch {
	case o.Generate != nil:
		slug = o.Generate(text, o.Separator)
	case o.ascii:
		slug = str.SlugWith(str.ASCII(text), o.Separator)
		if slug == "" {
			// str.ASCII drops scripts it has no table for, such as
			// Devanagari, so keep the original letters instead.
			slug = str.SlugWith(text, o.Separator)
		}
	default:
		slug = str.SlugWith(text, o.Separator)
	}

	return o.truncate(slug, o.MaxLength)
}

// truncate shortens slug to at most n characters without leaving a
// separator at its end. Zero means no limit.
func (o resolved) truncate(slug string, n int) string {
	if n <= 0 || len([]rune(slug)) <= n {
		return slug
	}

	return strings.TrimRight(string([]rune(slug)[:n]), o.Separator)
}

// withSuffix returns base with the suffix n, shortening base so the result
// fits MaxLength.
func (o resolved) withSuffix(base string, n int) string {
	suffix := fmt.Sprintf("%s%d", o.Separator, n)
	if o.MaxLength > 0 {
		base = o.truncate(base, o.MaxLength-len([]rune(suffix)))
	}

	return base + suffix
}

// matches reports whether slug is base, or base with a numeric suffix, as
// unique produces it.
func (o resolved) matches(slug, base string) bool {
	if slug == base {
		return true
	}
	rest, ok := strings.CutPrefix(slug, base+o.Separator)

	return ok && rest != "" && strings.Trim(rest, "0123456789") == ""
}
