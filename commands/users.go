package commands

import (
	"cmp"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/actions"
	"app/models"
)

// CreateUser adds an account that signs in with a password, and prints the
// password it was given.
type CreateUser struct {
	name  string
	admin bool
}

func (*CreateUser) Name() string { return "users:create" }
func (*CreateUser) Description() string {
	return "Create an account and print its generated password"
}

func (u *CreateUser) Flags(flags *flag.FlagSet) {
	flags.StringVar(&u.name, "name", "", "The account's display `name` (default: the email's local part)")
	flags.BoolVar(&u.admin, "admin", false, "Make the account an instance admin")
}

func (*CreateUser) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "EMAIL", Description: "The email address to sign in with", Required: true}}
}

func (u *CreateUser) Run(ctx context.Context, c *console.Console) error {
	email := strings.ToLower(strings.TrimSpace(c.Args[0]))
	local, _, _ := strings.Cut(email, "@")
	taken, err := model.Query[models.User]().Where("email", "=", email).Exists(ctx)
	if err != nil {
		return err
	}
	if taken {
		return fmt.Errorf("an account already uses %s", email)
	}

	password := rand.Text()
	if _, err := actions.CreateUser(ctx, cmp.Or(u.name, local), email, password, u.admin); err != nil {
		return err
	}
	c.Successf("Created %s.", email)
	c.Line(password)
	return nil
}

// ResetPassword gives an account a new generated password, which signs it out
// everywhere, and prints it.
type ResetPassword struct{}

func (*ResetPassword) Name() string { return "users:password" }
func (*ResetPassword) Description() string {
	return "Give an account a new generated password and print it"
}

func (*ResetPassword) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "EMAIL", Description: "The account's email address", Required: true}}
}

func (*ResetPassword) Run(ctx context.Context, c *console.Console) error {
	email := strings.ToLower(strings.TrimSpace(c.Args[0]))
	user, err := model.Query[models.User]().Where("email", "=", email).First(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("no account uses %s", email)
	}
	if err != nil {
		return err
	}

	password := rand.Text()
	hashed, err := hash.Make(ctx, password)
	if err != nil {
		return err
	}
	user.Password = &hashed
	if err := model.Save(ctx, &user); err != nil {
		return err
	}
	c.Successf("Reset the password of %s.", email)
	c.Line(password)
	return nil
}
