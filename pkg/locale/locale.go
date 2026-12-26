// Package locale negotiates the response language from Accept-Language and
// carries it through context.Context.
package locale

import (
	"context"
	"strconv"
	"strings"
)

// Supported locales. The first one is the default.
const (
	English    = "en"
	Indonesian = "id"
	Default    = English
)

var supported = map[string]bool{English: true, Indonesian: true}

// IsSupported reports whether tag (e.g. "id") is a supported locale.
func IsSupported(tag string) bool { return supported[tag] }

// Negotiate picks the best supported locale from an Accept-Language header,
// honouring q-values and matching on the primary subtag ("id-ID" -> "id").
func Negotiate(acceptLanguage string) string {
	best, bestQ := Default, -1.0
	for _, part := range strings.Split(acceptLanguage, ",") {
		tag, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		primary := strings.ToLower(strings.TrimSpace(strings.SplitN(tag, "-", 2)[0]))
		if !supported[primary] {
			continue
		}
		q := 1.0
		if v, ok := strings.CutPrefix(strings.TrimSpace(params), "q="); ok {
			if parsed, err := strconv.ParseFloat(v, 64); err == nil {
				q = parsed
			}
		}
		if q > bestQ {
			best, bestQ = primary, q
		}
	}
	return best
}

type ctxKey struct{}

// WithContext returns a copy of ctx carrying the locale.
func WithContext(ctx context.Context, loc string) context.Context {
	return context.WithValue(ctx, ctxKey{}, loc)
}

// FromContext returns the locale stored in ctx, or Default.
func FromContext(ctx context.Context) string {
	if loc, ok := ctx.Value(ctxKey{}).(string); ok && loc != "" {
		return loc
	}
	return Default
}
