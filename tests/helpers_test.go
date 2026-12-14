package tests

// Shared helpers for handler tests.

import (
	"net/url"
)

func form(vals map[string][]string) url.Values { return url.Values(vals) }
