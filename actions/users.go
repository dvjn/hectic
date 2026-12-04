package actions

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"go.laravel.com/model"

	"app/models"
)

var handleJunk = regexp.MustCompile(`[^a-z0-9_-]+`)

// FreeHandle turns the first usable of the candidates (a username, an email
// address) into a handle no user has yet: lowercase letters, digits, _ and -,
// with a number added on a clash.
func FreeHandle(ctx context.Context, candidates ...string) (string, error) {
	base := "user"
	for _, c := range candidates {
		if h := cleanHandle(c); len(h) >= 2 {
			base = h
			break
		}
	}

	handle := base
	for n := 2; ; n++ {
		taken, err := model.Query[models.User]().WhereEq("handle", handle).Exists(ctx)
		if err != nil || !taken {
			return handle, err
		}
		suffix := strconv.Itoa(n)
		handle = base[:min(len(base), 32-len(suffix))] + suffix
	}
}

func cleanHandle(s string) string {
	s, _, _ = strings.Cut(s, "@")
	s = handleJunk.ReplaceAllString(strings.ToLower(s), "_")
	s = strings.Trim(s, "_-")
	return s[:min(len(s), 32)]
}
