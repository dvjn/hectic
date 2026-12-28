package jobs

import (
	"context"
	"time"

	"go.laravel.com/queue"

	"app/actions"
)

// SendSignInCode emails a sign-in code to an address, if an account has it.
// It's queued for any address, so how long the page takes to answer doesn't
// tell whether there is one.
type SendSignInCode struct {
	Email string
}

func (SendSignInCode) JobName() string { return "sign_in_codes.send" }

func (SendSignInCode) JobOptions() queue.Options {
	return queue.Options{Tries: 3, Backoff: []time.Duration{5 * time.Second, 30 * time.Second}}
}

func (j SendSignInCode) Handle(ctx context.Context) error {
	return actions.SendSignInCode(ctx, j.Email)
}
