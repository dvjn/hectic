package sessions

import (
	"errors"
	"net/url"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Create shows the sign-in page. With the install's single sign-on on it goes
// by steps: the email, the ways that email can sign in, the password.
// Without, it's one form; and on a fresh install, the form that makes the
// first account.
func Create(r *web.Request) *web.Response {
	install, err := actions.LoadInstallSSO(r)
	if err != nil {
		return web.Fail(err)
	}
	anyone, err := model.Query[models.User]().Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	steps := install.Enabled()

	var chosen *methods
	if m, ok := r.Session().Value[methods](methodsKey); ok && steps {
		chosen = &m
	}
	return inertia.Render("SignIn", inertia.Props{
		"setup":   !anyone && !install.Enabled(),
		"steps":   steps,
		"methods": chosen,
	})
}

type Email struct {
	Email string `json:"email" transform:"lowercase"`
}

func (f *Email) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email, rule.Required, rule.Email))
}

// Methods takes the email step: on to the email's sign-in options, or
// straight to the password when it has no single sign-on. The answer doesn't
// tell whether an account exists or how it signs in.
func Methods(r *web.Request) *web.Response {
	form, err := r.Validate[Email]()
	if err != nil {
		return web.Fail(err)
	}
	provider, err := ssoFor(r, form.Email)
	if err != nil {
		return web.Fail(err)
	}
	chosen := methods{Email: form.Email, SSO: provider, Step: optionsStep}
	if provider == nil {
		chosen.Step = passwordStep
	}
	r.Session().Put(methodsKey, chosen)
	return web.RedirectRoute("login")
}

// UsePassword goes from the email's sign-in options to the password step.
func UsePassword(r *web.Request) *web.Response {
	if chosen, ok := r.Session().Value[methods](methodsKey); ok {
		chosen.Step = passwordStep
		r.Session().Put(methodsKey, chosen)
	}
	return web.RedirectRoute("login")
}

// ssoFor is the single sign-on an email goes through: the install's
// provider while it's on, else nil.
func ssoFor(r *web.Request, email string) (*sso, error) {
	install, err := actions.LoadInstallSSO(r)
	if err != nil {
		return nil, err
	}
	if install.Enabled() {
		return &sso{URL: "/auth/oidc?login_hint=" + url.QueryEscape(email)}, nil
	}
	return nil, nil
}

// ForgetMethods goes back to asking for an email.
func ForgetMethods(r *web.Request) *web.Response {
	r.Session().Forget(methodsKey)
	return web.RedirectRoute("login")
}

const methodsKey = "sign_in_methods"

const (
	optionsStep  = "options"
	passwordStep = "password"
)

type methods struct {
	Email string `json:"email"`
	SSO   *sso   `json:"sso"`
	Step  string `json:"step"`
}

// sso is where an email signs in with single sign-on.
type sso struct {
	URL string `json:"url"`
}

type SignIn struct {
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *SignIn) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required),
	)
}

// Store signs in with an email and password, allowing five wrong passwords a
// minute for each address and client.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[SignIn]()
	if err != nil {
		return web.Fail(err)
	}

	limit := rate.PerMinute(5)
	key := "sign-in:" + form.Email + "|" + r.IP()
	if _, err := rate.Check(r, key, limit); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("password", "Too many tries. Wait :seconds seconds."))
		}
		return web.Fail(err)
	}

	user, err := auth.Validate[models.User](r, form.Email, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		if err := rate.Hit(r, key, limit); err != nil {
			return web.Fail(err)
		}
		return web.Invalid("password", "Wrong email or password.")
	}
	if err := rate.Clear(r, key); err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, user, true); err != nil {
		return web.Fail(err)
	}
	r.Session().Forget(methodsKey)

	return auth.RedirectIntended("/")
}

func Destroy(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	inertia.ClearHistory(r)

	return web.RedirectRoute("login")
}
