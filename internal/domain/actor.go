package domain

import (
	"os"
	"os/user"
	"strings"
)

// ResolveActor applies the documented explicit, environment, then OS-user order.
// An explicit value is normally supplied by a CLI flag.
func ResolveActor(explicit string) (string, error) {
	username := ""
	if current, err := user.Current(); err == nil {
		username = current.Username
	}
	return ResolveActorValues(explicit, os.Getenv("BACKLOG_ACTOR"), username)
}

// ResolveActorValues resolves an actor from injectable values, which is useful for
// tests and for adapters that already know the operating-system username.
func ResolveActorValues(explicit, environment, username string) (string, error) {
	for _, candidate := range []string{explicit, environment} {
		if candidate != "" {
			if err := ValidateActor("actor", candidate); err != nil {
				return "", err
			}
			return candidate, nil
		}
	}
	if strings.TrimSpace(username) == "" {
		return "", &FieldError{Field: "actor", Reason: "no actor was supplied and OS username is unavailable"}
	}
	if err := ValidateActor("actor", "user:"+username); err != nil {
		return "", err
	}
	return "user:" + username, nil
}
