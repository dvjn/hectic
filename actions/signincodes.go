package actions

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"strconv"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/mail"
	"go.laravel.com/model"

	"app/mails"
	"app/models"
	"app/services"
)

// A sign-in code works once, for CodeLifetime, and stops working after
// codeTries wrong guesses; asking for another replaces it.
const (
	CodeLifetime = 10 * time.Minute
	codeTries    = 5
)

type signInCode struct {
	Hash    string    `json:"hash"`
	Tries   int       `json:"tries"`
	Expires time.Time `json:"expires"`
}

func codeKey(email string) string { return "sign-in-code:" + email }

// IssueSignInCode makes a new sign-in code for user, replacing any earlier one.
func IssueSignInCode(ctx context.Context, user *models.User) (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	hashed, err := hash.Make(ctx, code)
	if err != nil {
		return "", err
	}
	stored := signInCode{Hash: hashed, Expires: date.Now(ctx).Add(CodeLifetime)}
	return code, cache.Put(ctx, codeKey(user.Email), stored, CodeLifetime)
}

// SendSignInCode emails a sign-in code to the active account with this email.
// It says nothing about whether there is one: no account, no email.
func SendSignInCode(ctx context.Context, email string) error {
	user, found, err := activeUser(ctx, email)
	if err != nil || !found {
		return err
	}
	code, err := IssueSignInCode(ctx, &user)
	if err != nil {
		return err
	}
	return mail.To(user).Send(ctx, mails.SignInCode{Name: user.Name, Code: code})
}

// CheckSignInCode is the active account with this email when code is its
// current sign-in code, which is then used up.
func CheckSignInCode(ctx context.Context, email, code string) (*models.User, error) {
	stored, ok, err := cache.Get[signInCode](ctx, codeKey(email))
	if err != nil {
		return nil, err
	}
	if !ok {
		// Takes as long as checking a code, so the time doesn't tell whether one was sent.
		_, err := hash.Make(ctx, code)
		return nil, err
	}
	if !hash.Check(code, stored.Hash) {
		stored.Tries++
		left := stored.Expires.Sub(date.Now(ctx))
		if stored.Tries >= codeTries || left <= 0 {
			return nil, cache.Forget(ctx, codeKey(email))
		}
		return nil, cache.Put(ctx, codeKey(email), stored, left)
	}
	if err := cache.Forget(ctx, codeKey(email)); err != nil {
		return nil, err
	}
	user, found, err := activeUser(ctx, email)
	if err != nil || !found {
		return nil, err
	}
	return &user, nil
}

func activeUser(ctx context.Context, email string) (models.User, bool, error) {
	users, err := model.Query[models.User]().WhereEq("email", email).WhereNull("suspended_at").Limit(1).Get(ctx)
	if err != nil || len(users) == 0 {
		return models.User{}, false, err
	}
	return users[0], true, nil
}

// PasswordsSwitch is whether accounts sign in with passwords:
// PASSWORDS_ENABLED when the environment sets it, else the instance's
// setting, on unless turned off. Off, sign-in codes and SSO are the only ways
// in, and nothing offers to set or reset a password.
type PasswordsSwitch struct {
	On bool
	// Locked is the environment variable that sets it, if one does.
	Locked string
}

const passwordsSetting = "passwords.enabled"

// LoadPasswordsSwitch reads the switch as it stands now.
func LoadPasswordsSwitch(ctx context.Context) (PasswordsSwitch, error) {
	if env := services.From(ctx).PasswordsEnabled; env != nil {
		return PasswordsSwitch{On: *env, Locked: "PASSWORDS_ENABLED"}, nil
	}
	values, err := db.Select[string](ctx, "select value from instance_settings where key = ?", passwordsSetting)
	if err != nil {
		return PasswordsSwitch{}, err
	}
	on := true
	if len(values) > 0 {
		on, _ = strconv.ParseBool(values[0])
	}
	return PasswordsSwitch{On: on}, nil
}

// SavePasswordsSwitch turns passwords on or off for the install. Accounts
// keep their passwords, which work again once passwords are back on.
func SavePasswordsSwitch(ctx context.Context, on bool) error {
	now := date.Now(ctx)
	_, err := db.Table("instance_settings").Upsert(ctx,
		[]db.Values{{"key": passwordsSetting, "value": strconv.FormatBool(on), "created_at": now, "updated_at": now}},
		[]string{"key"}, []string{"value", "updated_at"})
	return err
}
