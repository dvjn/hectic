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

// Create shows the sign-in page. With single sign-on anywhere on the install
// it goes by steps: the email, the ways that email's domain can sign in, the
// password. Without, it's one form; and on a fresh install without its own
// provider, the form that makes the first account.
func Create(r *web.Request) *web.Response {
	install, err := actions.LoadInstallSSO(r)
	if err != nil {
		return web.Fail(err)
	}
	anyone, err := model.Query[models.User]().Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	// Anything on the install that signs in with single sign-on.
	steps := install.Enabled()
	if !steps {
		if steps, err = model.Query[models.IdentityProvider]().WhereEq("enabled", true).Exists(r); err != nil {
			return web.Fail(err)
		}
	}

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
// straight to the password when its domain has no single sign-on. That goes
// by the domain alone, so the answer doesn't tell whether an account exists
// or how it signs in.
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

// ssoFor is the single sign-on an email goes through: the provider of the
// workspace that verified its domain, else the install's when it signs in
// that domain, else nil.
func ssoFor(r *web.Request, email string) (*sso, error) {
	workspace, _, err := actions.ProviderForEmail(r, email)
	if err != nil {
		return nil, err
	}
	hint := "?login_hint=" + url.QueryEscape(email)
	if workspace != nil {
		return &sso{URL: "/auth/oidc/w/" + workspace.Slug + hint}, nil
	}
	install, err := actions.LoadInstallSSO(r)
	if err != nil {
		return nil, err
	}
	if install.Enabled() && install.Covers(email) {
		return &sso{URL: "/auth/oidc" + hint}, nil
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

// sso is where an email signs in with single sign-on: its workspace's
// provider or the install's, which read the same to the person signing in.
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
// minute for each address and client. A right password still doesn't sign in
// a member whose workspace requires single sign-on.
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
	required, err := requiredSSO(r, user)
	if err != nil {
		return web.Fail(err)
	}
	if required != nil {
		r.Session().Put(methodsKey, methods{Email: user.Email, SSO: required, Step: passwordStep})
		return web.Invalid("sso", "Your workspace requires SSO.")
	}
	if err := auth.Login(r, user, true); err != nil {
		return web.Fail(err)
	}
	r.Session().Forget(methodsKey)

	return auth.RedirectIntended("/")
}

// requiredSSO is the single sign-on someone with the right password must use
// instead: that of the workspace that verified their email's domain, when it
// requires it of them. Its admins and instance admins sign in either way, so
// a broken provider can't lock everyone out; so does a member whose email
// the provider doesn't speak for, who is sent to it on opening the workspace.
func requiredSSO(r *web.Request, user *models.User) (*sso, error) {
	if user.IsAdmin {
		return nil, nil
	}
	workspace, provider, err := actions.ProviderForEmail(r, user.Email)
	if err != nil || provider == nil || !provider.RequireSSO {
		return nil, err
	}
	role, err := models.RoleIn(r, workspace.ID, user.ID)
	if err != nil || role == "" || role.Manages() {
		return nil, err
	}
	return ssoFor(r, user.Email)
}

func Destroy(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	inertia.ClearHistory(r)

	return web.RedirectRoute("login")
}
