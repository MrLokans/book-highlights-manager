// Package oauth2 implements OAuth2 authorization flows and token management.
package oauth2

import "errors"

// ErrTokenNotFound means the account has no stored token, e.g. it was disconnected.
var ErrTokenNotFound = errors.New("token not found")
