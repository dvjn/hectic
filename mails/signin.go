package mails

import (
	"context"

	"go.laravel.com/mail"
)

// SignInCode is the code that signs its recipient in, in place of a password.
type SignInCode struct {
	Name string
	Code string
}

func (m SignInCode) Build(context.Context) mail.Message {
	return mail.Message{
		Subject: "Your sign-in code: " + m.Code,
		View:    "mails.sign-in-code",
		Data:    m,
	}
}

// Invite tells someone an account was made for them, which signs in with a
// code sent to their email.
type Invite struct {
	Name string
	By   string
}

func (m Invite) Build(context.Context) mail.Message {
	return mail.Message{
		Subject: "You're invited to Hectic",
		View:    "mails.invite",
		Data:    m,
	}
}
