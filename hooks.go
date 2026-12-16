package sluggable

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// EmptySlugError is returned when a model's From columns hold no text that
// a slug can be made from, such as a title of only punctuation.
type EmptySlugError struct {
	// Model is the model's type name.
	Model string
	// From names the columns the slug is made from.
	From []string
}

// Error describes the empty slug.
func (e *EmptySlugError) Error() string {
	return fmt.Sprintf("sluggable: %s's %s hold no letters or digits to make a slug from", e.Model, strings.Join(e.From, " and "))
}

// StatusCode returns 422, since the input that fills the columns is invalid.
func (e *EmptySlugError) StatusCode() int { return http.StatusUnprocessableEntity }

// Creating fills m's slug before it is inserted. Call it from the model's
// Creating hook:
//
//	func (p *Post) Creating(ctx context.Context) error {
//		return sluggable.Creating(ctx, p)
//	}
//
// A slug set by hand is kept and made unique, or kept exactly as it is with
// Options.PreventOverwrite. Otherwise Creating makes the slug from the From
// columns, then appends -2, -3, and so on until no other row in the scope
// holds it.
func Creating[M any](ctx context.Context, m *M) error {
	o, err := optionsOf(ctx, m)
	if err != nil {
		return err
	}
	v := reflect.ValueOf(m).Elem()
	scope := scopeOf(v, nil, o.Scope)

	slug := fieldText(v, o.To)
	if slug != "" {
		if o.PreventOverwrite || o.AllowDuplicates {
			return nil
		}
		slug, err = unique[M](ctx, o, o.truncate(slug, o.MaxLength), scope, nil)
		if err != nil {
			return err
		}

		return setText(v, o.To, slug)
	}

	base := o.slugify(sourceText(v, nil, o.From))
	if base == "" {
		return &EmptySlugError{Model: v.Type().Name(), From: o.From}
	}
	slug = base
	if !o.AllowDuplicates {
		if slug, err = unique[M](ctx, o, base, scope, nil); err != nil {
			return err
		}
	}

	return setText(v, o.To, slug)
}

// Updating keeps m's slug unique and, with Options.OnUpdate, in step with
// its From columns. Call it from the model's Updating hook:
//
//	func (p *Post) Updating(ctx context.Context, values db.Values) error {
//		return sluggable.Updating(ctx, p, values)
//	}
//
// When values write a new slug by hand, Updating makes it unique (or keeps
// it as it is with Options.PreventOverwrite). With OnUpdate, a write that
// leaves the stored slug no longer matching the From columns gets a fresh
// slug. Since model.Save writes every column from the struct, a slug edited
// on the struct and saved with OnUpdate on is replaced unless it still
// matches the From columns; use model.Update to change a slug by hand.
func Updating[M any](ctx context.Context, m *M, values db.Values) error {
	o, err := optionsOf(ctx, m)
	if err != nil {
		return err
	}
	v := reflect.ValueOf(m).Elem()
	current := fieldText(v, o.To)
	key := model.Keys([]M{*m})[0]
	scope := scopeOf(v, values, o.Scope)
	if scope == nil {
		// A scope column is written with a SQL expression, so its new value
		// isn't known here.
		return nil
	}

	if raw, ok := values[o.To]; ok && text(raw) != current {
		if _, expr := raw.(db.Expr); expr || o.PreventOverwrite || o.AllowDuplicates || text(raw) == "" {
			return nil
		}
		slug, err := unique[M](ctx, o, o.truncate(text(raw), o.MaxLength), scope, key)
		if err != nil {
			return err
		}
		values[o.To] = valueFor(v, o.To, slug)

		return nil
	}

	if !o.OnUpdate || o.PreventOverwrite && current != "" {
		return nil
	}
	for _, column := range o.From {
		if _, expr := values[column].(db.Expr); expr {
			return nil
		}
	}
	base := o.slugify(sourceText(v, values, o.From))
	if base == "" {
		return &EmptySlugError{Model: v.Type().Name(), From: o.From}
	}
	if o.matches(current, base) {
		return nil
	}
	slug := base
	if !o.AllowDuplicates {
		if slug, err = unique[M](ctx, o, base, scope, key); err != nil {
			return err
		}
	}
	values[o.To] = valueFor(v, o.To, slug)

	return nil
}

// Regenerate makes a fresh slug for m from its From columns and saves it,
// whatever Options.OnUpdate says. Use it to backfill slugs for rows that
// existed before the model became sluggable:
//
//	for _, post := range posts {
//		if err := sluggable.Regenerate(ctx, &post); err != nil {
//			return err
//		}
//	}
func Regenerate[M any](ctx context.Context, m *M) error {
	o, err := optionsOf(ctx, m)
	if err != nil {
		return err
	}
	v := reflect.ValueOf(m).Elem()
	base := o.slugify(sourceText(v, nil, o.From))
	if base == "" {
		return &EmptySlugError{Model: v.Type().Name(), From: o.From}
	}
	if o.matches(fieldText(v, o.To), base) {
		return nil
	}
	slug := base
	if !o.AllowDuplicates {
		if slug, err = unique[M](ctx, o, base, scopeOf(v, nil, o.Scope), model.Keys([]M{*m})[0]); err != nil {
			return err
		}
	}

	return model.Update(ctx, m, db.Values{o.To: valueFor(v, o.To, slug)})
}

// sourceText joins the From columns' values, taking each from values when
// the write sets it and from the model otherwise.
func sourceText(v reflect.Value, values db.Values, from []string) string {
	parts := make([]string, 0, len(from))
	for _, column := range from {
		var part string
		if value, ok := values[column]; ok {
			part = text(value)
		} else {
			part = fieldText(v, column)
		}
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}

	return strings.Join(parts, " ")
}

// scopeOf returns the values of the scope columns, taking each from values
// when the write sets it. It returns nil when a write sets one with a SQL
// expression, whose value isn't known.
func scopeOf(v reflect.Value, values db.Values, columns []string) map[string]any {
	scope := make(map[string]any, len(columns))
	for _, column := range columns {
		if value, ok := values[column]; ok {
			if _, expr := value.(db.Expr); expr {
				return nil
			}
			scope[column] = value
			continue
		}
		if f, ok := field(v, column); ok {
			scope[column] = f.Interface()
		} else {
			scope[column] = nil
		}
	}

	return scope
}

// unique returns base, or base with the lowest free suffix, so that no
// other row of M in the scope holds it. exclude is the key of the row being
// updated, or nil on create.
func unique[M any](ctx context.Context, o resolved, base string, scope map[string]any, exclude any) (string, error) {
	// Every candidate starts with prefix, so one query reads every slug
	// that could collide. A slug that fits MaxLength only with a shorter
	// base still starts with the prefix while the suffix is under 6 digits.
	prefix := base
	if o.MaxLength > 0 {
		prefix = o.truncate(base, o.MaxLength-len([]rune(o.Separator))-6)
	}

	// A wildcard in the prefix, such as a _ separator or a % in a slug
	// written by hand, only reads a few more rows: the slugs are compared
	// exactly below.
	q := model.Query[M]().WhereLike(o.To, prefix+"%", true)
	for column, value := range scope {
		if isNil(value) {
			q = q.WhereNull(column)
		} else {
			q = q.WhereEq(column, value)
		}
	}
	if exclude != nil {
		q = q.WhereNe(keyColumn[M](), exclude)
	}
	slugs, err := q.Pluck[string](ctx, o.To)
	if err != nil {
		return "", err
	}
	taken := make(map[string]bool, len(slugs))
	for _, slug := range slugs {
		taken[slug] = true
	}

	if !taken[base] {
		return base, nil
	}
	for n := o.SuffixStart; n < o.SuffixStart+100_000; n++ {
		if candidate := o.withSuffix(base, n); !taken[candidate] {
			return candidate, nil
		}
	}

	return "", fmt.Errorf("sluggable: every suffix of %s is taken", base)
}

// isNil reports whether value is nil or a nil pointer.
func isNil(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)

	return v.Kind() == reflect.Pointer && v.IsNil()
}
