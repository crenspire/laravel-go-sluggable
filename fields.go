package sluggable

import (
	"fmt"
	"reflect"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// field returns the struct field of v that holds column, or false when the
// model has no such column or it sits under a nil embedded pointer.
func field(v reflect.Value, column string) (reflect.Value, bool) {
	for _, f := range db.Fields(v.Type()) {
		if f.Column != column {
			continue
		}
		value, err := v.FieldByIndexErr(f.Index)

		return value, err == nil
	}

	return reflect.Value{}, false
}

// text returns a column value as the text a slug is made from: strings as
// they are, nil pointers as "", and anything else formatted with fmt.
func text(value any) string {
	if value == nil {
		return ""
	}
	v := reflect.ValueOf(value)
	for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return ""
		}
		v = v.Elem()
	}
	if s, ok := v.Interface().(fmt.Stringer); ok {
		return s.String()
	}
	if v.Kind() == reflect.String {
		return v.String()
	}

	return fmt.Sprint(v.Interface())
}

// fieldText returns the text of m's column, or "" when it has none.
func fieldText(v reflect.Value, column string) string {
	f, ok := field(v, column)
	if !ok {
		return ""
	}

	return text(f.Interface())
}

// setText writes slug into the field that holds column: a string, a named
// string type, or a pointer to one.
func setText(v reflect.Value, column, slug string) error {
	f, ok := field(v, column)
	if !ok {
		return fmt.Errorf("sluggable: %s has no %s column to hold its slug", v.Type().Name(), column)
	}
	switch {
	case f.Kind() == reflect.String:
		f.SetString(slug)
	case f.Kind() == reflect.Pointer && f.Type().Elem().Kind() == reflect.String:
		p := reflect.New(f.Type().Elem())
		p.Elem().SetString(slug)
		f.Set(p)
	default:
		return fmt.Errorf("sluggable: %s's %s column is a %s, but a slug needs a string or *string field", v.Type().Name(), column, f.Type())
	}

	return nil
}

// valueFor returns slug as the value a write gives column: a *string when
// the model's field is a pointer, and a string otherwise.
func valueFor(v reflect.Value, column, slug string) any {
	if f, ok := field(v, column); ok && f.Kind() == reflect.Pointer {
		return &slug
	}

	return slug
}

// keyColumn returns the column of M's primary key.
func keyColumn[M any]() string {
	t := reflect.TypeFor[M]()
	key, err := model.KeyField(t)
	if err != nil {
		return "id"
	}
	for _, f := range db.Fields(t) {
		if slices.Equal(f.Index, key.Index) {
			return f.Column
		}
	}

	return "id"
}
