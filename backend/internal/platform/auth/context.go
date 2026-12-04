package auth

import "context"

type ctxKey struct{}
type platformCtxKey struct{}

func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

// PrincipalFrom mengambil identitas terautentikasi dari context request.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(ctxKey{}).(Principal)
	return p, ok
}

func WithPlatformPrincipal(ctx context.Context, p PlatformPrincipal) context.Context {
	return context.WithValue(ctx, platformCtxKey{}, p)
}

func PlatformPrincipalFrom(ctx context.Context) (PlatformPrincipal, bool) {
	p, ok := ctx.Value(platformCtxKey{}).(PlatformPrincipal)
	return p, ok
}
