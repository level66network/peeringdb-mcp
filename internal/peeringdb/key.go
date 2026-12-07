package peeringdb

import (
	"context"
	"crypto/sha256"
	"strings"
)

const maxKeyLength = 256

type contextKey struct{}

type keyID [sha256.Size]byte

func identify(key string) keyID {
	return sha256.Sum256([]byte(key))
}

func WithKey(ctx context.Context, key string) context.Context {
	return context.WithValue(ctx, contextKey{}, key)
}

// Identity returns a hash that stands for the API key of a context.
func Identity(ctx context.Context) ([sha256.Size]byte, error) {
	key, err := keyFrom(ctx)
	if err != nil {
		return keyID{}, err
	}
	return identify(key), nil
}

func keyFrom(ctx context.Context) (string, error) {
	value, _ := ctx.Value(contextKey{}).(string)
	key := strings.TrimSpace(value)
	// A client that has no value for a placeholder may send it as it is.
	if key == "" || strings.HasPrefix(key, "{{") || strings.HasPrefix(key, "${") {
		return "", ErrNoKey
	}
	invalid := func(r rune) bool { return r <= ' ' || r > '~' }
	if len(key) > maxKeyLength || strings.IndexFunc(key, invalid) >= 0 {
		return "", ErrKeyRejected
	}
	return key, nil
}
