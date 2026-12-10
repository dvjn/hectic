package models

import (
	"context"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/model"
)

type User struct {
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	Handle          string     `json:"handle"`
	Email           string     `json:"email"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	Password        *string    `json:"-"`
	RememberToken   *string    `json:"-"`
	OIDCIssuer      *string    `json:"-" db:"oidc_issuer"`
	OIDCSubject     *string    `json:"-" db:"oidc_subject"`
	IsAdmin         bool       `json:"is_admin"`
	SuspendedAt     *time.Time `json:"suspended_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}

// Users finds accounts for sign-in and for each request, leaving out
// suspended ones.
type Users struct {
	auth.ModelUsers[User]
}

func (Users) Find(ctx context.Context, id string) (*User, error) {
	user, err := model.Query[User]().WhereNull("suspended_at").Find(ctx, id)
	return auth.Found(&user, err)
}

func (Users) FindForLogin(ctx context.Context, email string) (*User, error) {
	user, err := model.Query[User]().WhereNull("suspended_at").Where("email", "=", email).First(ctx)
	return auth.Found(&user, err)
}

// ManageAccounts lets instance admins create, reset and suspend accounts.
func ManageAccounts() auth.Ability[User] {
	return func(user *User) error {
		return auth.Allow(user.IsAdmin)
	}
}
