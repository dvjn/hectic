package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func admin(u *models.User) { u.IsAdmin = true }

func TestTheFirstAccountIsAnAdmin(t *testing.T) {
	client := tests.New(t, noSSO)

	client.Command("users:create first@example.test").AssertSuccessful()
	client.Command("users:create second@example.test").AssertSuccessful()

	client.AssertDatabaseHas("users", db.Values{"email": "first@example.test", "is_admin": true})
	client.AssertDatabaseHas("users", db.Values{"email": "second@example.test", "is_admin": false})
}

func TestOnlyAdminsManageAccounts(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.User)
	other := client.Create(factories.User)

	client.ActingAs(&member).Get("/admin/users").AssertForbidden()
	client.ActingAs(&member).Post("/admin/users", url.Values{"email": {"x@example.test"}}).AssertForbidden()
	client.ActingAs(&member).Post("/admin/users/"+strconv.FormatInt(other.ID, 10)+"/password", nil).AssertForbidden()
}

func TestAdminsCreateAccountsWithAPasswordShownOnce(t *testing.T) {
	client := tests.New(t)
	boss := client.Create(factories.User, admin)

	client.ActingAs(&boss).Get("/admin/users").AssertOK().AssertInertia("Admin/Users")
	client.ActingAs(&boss).From("/admin/users").Post("/admin/users", url.Values{"email": {"New@Example.test"}}).
		AssertRedirect("/admin/users")
	client.AssertDatabaseHas("users", db.Values{"email": "new@example.test", "name": "new", "is_admin": false})
}

func TestSuspendedAccountsCantSignIn(t *testing.T) {
	client := tests.New(t, noSSO)
	boss := client.Create(factories.User, admin)
	user := withPassword(t, client, "correct horse")

	client.ActingAs(&boss).Patch("/admin/users/"+strconv.FormatInt(user.ID, 10), url.Values{"suspended": {"true"}}).AssertRedirect("/")
	client.AssertDatabaseMissing("users", db.Values{"id": user.ID, "suspended_at": nil})

	client.Post("/logout", nil)
	client.Post("/login", url.Values{"email": {user.Email}, "password": {"correct horse"}}).AssertInvalid("password").AssertGuest()
}

func TestAdminsCantChangeTheirOwnAccount(t *testing.T) {
	client := tests.New(t)
	boss := client.Create(factories.User, admin)

	client.ActingAs(&boss).Patch("/admin/users/"+strconv.FormatInt(boss.ID, 10), url.Values{"admin": {"false"}}).AssertForbidden()
}

func TestASuspendedSessionEndsOnItsNextRequest(t *testing.T) {
	client := tests.New(t, noSSO)
	user := withPassword(t, client, "correct horse")
	client.Post("/login", url.Values{"email": {user.Email}, "password": {"correct horse"}}).AssertAuthenticated()

	if _, err := db.Table("users").WhereEq("id", user.ID).Update(client.Context(), db.Values{"suspended_at": date.Now(client.Context())}); err != nil {
		t.Fatal(err)
	}
	client.Get("/account").AssertRedirect("/login")
}

func TestPeopleEditTheirProfileAndPassword(t *testing.T) {
	client := tests.New(t, noSSO)
	user := withPassword(t, client, "correct horse")
	taken := client.Create(factories.User)

	client.ActingAs(&user).Get("/account").AssertOK().AssertInertia("Account/Profile").AssertProp("account.email", user.Email)
	client.ActingAs(&user).Get("/account/password").AssertRedirect("/account/sign-in").AssertInertia("Account/SignIn").AssertProp("hasPassword", true)
	viaSSO := client.Create(factories.User, func(u *models.User) { u.Password = nil })
	client.ActingAs(&viaSSO).Get("/account/sign-in").AssertProp("hasPassword", false)
	client.ActingAs(&user).Patch("/account", url.Values{"name": {"New Name"}, "handle": {taken.Handle}}).AssertInvalid("handle")
	client.ActingAs(&user).Patch("/account", url.Values{"name": {"New Name"}, "handle": {"fresh_handle"}}).AssertValid()
	client.AssertDatabaseHas("users", db.Values{"id": user.ID, "name": "New Name", "handle": "fresh_handle"})

	client.ActingAs(&user).Put("/account/password", url.Values{
		"current_password": {"wrong"}, "password": {"battery staple"}, "password_confirmation": {"battery staple"},
	}).AssertInvalid("current_password")
	client.ActingAs(&user).Put("/account/password", url.Values{
		"current_password": {"correct horse"}, "password": {"battery staple"}, "password_confirmation": {"battery staple"},
	}).AssertValid()

	client.Post("/logout", nil)
	client.Post("/login", url.Values{"email": {user.Email}, "password": {"battery staple"}}).AssertAuthenticated()
}
