package sessions

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/jobs"
	"app/models"
)

// Create shows the sign-in page. With single sign-on anywhere on the install
// it goes by steps: the email, the ways that email's domain can sign in, the
// password. Without, it's one form. Where the install's single sign-on is the
// only way in, or is there for the first account, it's a button to it. On a
// fresh install without it, it's the form that makes the first account.
func Create(r *web.Request) *web.Response {
	ways, err := actions.LoadSignInMethods(r)
	if err != nil {
		return web.Fail(err)
	}
	anyone, err := model.Query[models.User]().Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	workspaces, err := model.Query[models.IdentityProvider]().WhereEq("enabled", true).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	// Anything on the install that signs in with single sign-on.
	steps := ways.SSO.Enabled() || workspaces

	var chosen *methods
	if m, ok := r.Session().Value[methods](methodsKey); ok && (m.Step == codeStep || steps && !ways.OnlySSO()) {
		chosen = &m
	}
	direct := ""
	if ways.SSO.Enabled() && (!anyone || ways.OnlySSO() && !workspaces) {
		direct = installSSO
	}
	return inertia.Render("SignIn", inertia.Props{
		"setup":     !anyone,
		"sso":       direct,
		"steps":     steps,
		"methods":   chosen,
		"passwords": ways.Passwords.On,
		"codes":     ways.EmailsCodes(),
	})
}

type Email struct {
	Email string `json:"email" transform:"lowercase"`
}

func (f *Email) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email, rule.Required, rule.Email))
}

// Methods takes the email step: on to the email's sign-in options, or
// straight to the only one. That's the password when its domain has no single
// sign-on, a code sent by email with passwords off, and single sign-on with
// codes off too. That goes by the domain alone, so
// the answer doesn't tell whether an account exists or how it signs in.
func Methods(r *web.Request) *web.Response {
	form, err := r.Validate[Email]()
	if err != nil {
		return web.Fail(err)
	}
	provider, err := ssoFor(r, form.Email)
	if err != nil {
		return web.Fail(err)
	}
	ways, err := actions.LoadSignInMethods(r)
	if err != nil {
		return web.Fail(err)
	}
	if ways.OnlySSO() {
		if provider == nil {
			return web.Invalid("email", "SSO isn't set up for this email. Ask an admin.")
		}
		return inertia.Location(provider.URL)
	}
	if provider != nil {
		r.Session().Put(methodsKey, methods{Email: form.Email, SSO: provider, Step: optionsStep})
		return web.RedirectRoute("login")
	}
	if !ways.Passwords.On {
		return sendCode(r, form.Email, nil)
	}
	r.Session().Put(methodsKey, methods{Email: form.Email, Step: passwordStep})
	return web.RedirectRoute("login")
}

// UsePassword goes from the email's sign-in options to the password step,
// while passwords are on.
func UsePassword(r *web.Request) *web.Response {
	passwords, err := actions.LoadPasswordsSwitch(r)
	if err != nil {
		return web.Fail(err)
	}
	if chosen, ok := r.Session().Value[methods](methodsKey); ok && passwords.On {
		chosen.Step = passwordStep
		r.Session().Put(methodsKey, chosen)
	}
	return web.RedirectRoute("login")
}

// SendCode queues a sign-in code to the email given, and goes on to the step
// that takes it. It answers the same, and as fast, whether or not an account
// has the email, and sends at most three a minute for each address and client
// network.
func SendCode(r *web.Request) *web.Response {
	form, err := r.Validate[Email]()
	if err != nil {
		return web.Fail(err)
	}
	ways, err := actions.LoadSignInMethods(r)
	if err != nil {
		return web.Fail(err)
	}
	if !ways.EmailsCodes() {
		return web.Invalid("email", "Email codes are off. Sign in another way.")
	}
	provider, err := ssoFor(r, form.Email)
	if err != nil {
		return web.Fail(err)
	}
	return sendCode(r, form.Email, provider)
}

// EnterCode opens the step that takes a sign-in code for ?email=, without
// sending one: users:code prints its address with the code.
func EnterCode(r *web.Request) *web.Response {
	form, err := r.Query[Email]()
	if err != nil {
		return web.RedirectRoute("login")
	}
	r.Session().Put(methodsKey, methods{Email: form.Email, Step: codeStep})
	return web.RedirectRoute("login")
}

func sendCode(r *web.Request, email string, provider *sso) *web.Response {
	if _, err := rate.Attempt(r, "sign-in-code:"+email+"|"+r.IPNetwork(), rate.PerMinute(3)); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("email", "Too many codes. Wait :seconds seconds."))
		}
		return web.Fail(err)
	}
	if _, err := queue.Dispatch(r, jobs.SendSignInCode{Email: email}); err != nil {
		return web.Fail(err)
	}
	r.Session().Put(methodsKey, methods{Email: email, SSO: provider, Step: codeStep})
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
		return &sso{URL: installSSO + hint}, nil
	}
	return nil, nil
}

// ForgetMethods goes back to asking for an email.
func ForgetMethods(r *web.Request) *web.Response {
	r.Session().Forget(methodsKey)
	return web.RedirectRoute("login")
}

const methodsKey = "sign_in_methods"

const installSSO = "/auth/oidc"

const (
	optionsStep  = "options"
	passwordStep = "password"
	codeStep     = "code"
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
	// Code is a sign-in code, in place of the password.
	Code string `json:"code"`
}

func (f *SignIn) Rules() validation.Rules {
	if f.Code != "" {
		return validation.For(f, rule.Field(&f.Email, rule.Required, rule.Email))
	}
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required),
	)
}

// Store signs in with an email and its password or sign-in code, allowing
// five wrong tries of each a minute for each address and client network;
// auth.Validate counts the passwords. Passwords work only while they're on.
// Either still doesn't sign in a member whose workspace requires single
// sign-on.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[SignIn]()
	if err != nil {
		return web.Fail(err)
	}

	var user *models.User
	field, wrong := "password", "Wrong email or password."
	if form.Code != "" {
		field, wrong = "code", "Wrong or expired code."
		key := "sign-in:" + form.Email + "|" + r.IPNetwork()
		if _, err := rate.Attempt(r, key, rate.PerMinute(5)); err != nil {
			if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
				return web.Fail(tooMany.On(field, "Too many tries. Wait :seconds seconds."))
			}
			return web.Fail(err)
		}
		if user, err = actions.CheckSignInCode(r, form.Email, strings.TrimSpace(form.Code)); err != nil {
			return web.Fail(err)
		}
		if user != nil {
			if err := rate.Clear(r, key); err != nil {
				return web.Fail(err)
			}
		}
	} else {
		passwords, err := actions.LoadPasswordsSwitch(r)
		if err != nil {
			return web.Fail(err)
		}
		if !passwords.On {
			return web.Invalid(field, "Passwords are off. Sign in another way.")
		}
		user, err = auth.Validate[models.User](r, form.Email, form.Password)
		// Its own message goes on the email, which the password step doesn't edit.
		if tooMany, ok := errors.AsType[*web.Error](err); ok && tooMany.Status == http.StatusTooManyRequests {
			return web.Invalid(field, "Too many tries. Wait "+tooMany.Header.Get("Retry-After")+" seconds.")
		}
		if err != nil {
			return web.Fail(err)
		}
	}
	if user == nil {
		return web.Invalid(field, wrong)
	}

	required, err := requiredSSO(r, user)
	if err != nil {
		return web.Fail(err)
	}
	if required != nil {
		r.Session().Put(methodsKey, methods{Email: user.Email, SSO: required, Step: field})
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
