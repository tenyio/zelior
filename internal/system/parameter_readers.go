package system

import (
	"context"
	"encoding/json"
	"strconv"
)

// Typed accessors never coerce between declared parameter types. Callers
// decide whether a missing or invalid setting permits a fallback.
func (p Parameters) typed(ctx context.Context, key, want string) (string, error) {
	value, kind, err := p.Value(ctx, key)
	if err != nil {
		return "", err
	}
	if kind != want {
		return "", ErrParameterValue
	}
	return value, nil
}

func (p Parameters) String(ctx context.Context, key string) (string, error) {
	return p.typed(ctx, key, "STRING")
}

func (p Parameters) Int(ctx context.Context, key string) (int64, error) {
	value, err := p.typed(ctx, key, "INTEGER")
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(value, 10, 64)
}

func (p Parameters) Bool(ctx context.Context, key string) (bool, error) {
	value, err := p.typed(ctx, key, "BOOLEAN")
	if err != nil {
		return false, err
	}
	return strconv.ParseBool(value)
}

// ReadJSON decodes a fresh object on every call, including cache hits.
func ReadJSON[T any](ctx context.Context, p Parameters, key string) (T, error) {
	var v T
	value, err := p.typed(ctx, key, "JSON")
	if err != nil {
		return v, err
	}
	if err := json.Unmarshal([]byte(value), &v); err != nil {
		var zero T
		return zero, err
	}
	return v, nil
}
