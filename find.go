package sluggable

import (
	"context"
	"reflect"

	"go.laravel.com/model"
	"go.laravel.com/str"
)

// Column returns the column that holds M's slug: its Options.To, or the
// package's Config.Column.
func Column[M any](ctx context.Context) string {
	var m M
	if s, ok := any(&m).(slugger); ok {
		if to := s.SlugOptions().To; to != "" {
			return to
		}
	}

	return From(ctx).Config().Column
}

// FindBySlug returns the M whose slug is slug. It returns *db.NotFoundError,
// which web.Fail turns into a 404, when no row has it:
//
//	post, err := sluggable.FindBySlug[models.Post](r, "hello-world")
func FindBySlug[M any](ctx context.Context, slug string) (M, error) {
	return model.Query[M]().WhereEq(Column[M](ctx), slug).First(ctx)
}

// FindBySlugWhere is FindBySlug within a scope, for slugs that are unique
// per tenant or per parent:
//
//	post, err := sluggable.FindBySlugWhere(r, "hello-world", func(q *model.Builder[models.Post]) *model.Builder[models.Post] {
//		return q.WhereEq("tenant_id", tenant.ID)
//	})
func FindBySlugWhere[M any](ctx context.Context, slug string, scope func(q *model.Builder[M]) *model.Builder[M]) (M, error) {
	return model.Query[M]().Scope(scope).WhereEq(Column[M](ctx), slug).First(ctx)
}

// FromRoute returns the M whose slug is the route parameter param, which
// defaults to the model's snake-case name, as model.FromRoute's does. Like
// model.FromRoute it returns *db.NotFoundError when no row matches:
//
//	route.Get("/posts/{post}", posts.Show)
//
//	post, err := sluggable.FromRoute[models.Post](r)
//
// To bind every route of a model by its slug instead, give the model a
// RouteKeyName method that returns "slug" and use model.FromRoute, or name
// the column in the route, as in /posts/{post:slug}.
func FromRoute[M any](r model.Request, param ...string) (M, error) {
	name := str.Snake(reflect.TypeFor[M]().Name())
	if len(param) > 0 {
		name = param[0]
	}

	return model.FromRouteBy[M](r, name, Column[M](r))
}
