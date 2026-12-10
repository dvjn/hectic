package feature_test

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/services"
	"app/tests"
)

// fakeDNS answers TXT lookups from records; a name it has no records for
// doesn't exist, and down makes every lookup time out.
type fakeDNS struct {
	records map[string][]string
	down    bool
}

func (d *fakeDNS) lookupTXT(_ context.Context, name string) ([]string, error) {
	if d.down {
		return nil, &net.DNSError{Err: "i/o timeout", Name: name, IsTimeout: true}
	}
	values, ok := d.records[name]
	if !ok {
		return nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
	}
	return values, nil
}

func fakeDNSFor(client *laraveltest.Client) *fakeDNS {
	dns := &fakeDNS{records: map[string][]string{}}
	services.From(client.Context()).LookupTXT = dns.lookupTXT
	return dns
}

func (d *fakeDNS) publish(claim *models.DomainClaim) {
	d.records[actions.ChallengeName(claim)] = append(d.records[actions.ChallengeName(claim)], actions.ChallengeValue(claim))
}

func claimDomain(t *testing.T, client *laraveltest.Client, domain string) *models.DomainClaim {
	t.Helper()
	workspace := client.Create(factories.Workspace)
	claim, err := actions.ClaimDomain(client.Context(), &workspace, domain)
	if err != nil {
		t.Fatal(err)
	}
	return claim
}

func reloadClaim(t *testing.T, client *laraveltest.Client, claim *models.DomainClaim) *models.DomainClaim {
	t.Helper()
	got, err := model.Find[models.DomainClaim](client.Context(), claim.ID)
	if err != nil {
		t.Fatal(err)
	}
	return &got
}

func TestClaimingADomainNormalizesIt(t *testing.T) {
	client := tests.New(t)

	for input, want := range map[string]string{
		" Example.COM. ":     "example.com",
		"mail.example.co.uk": "mail.example.co.uk",
		"Bücher.example":     "xn--bcher-kva.example",
	} {
		claim := claimDomain(t, client, input)
		if claim.Domain != want {
			t.Errorf("%q: domain = %q, want %q", input, claim.Domain, want)
		}
	}

	claim := claimDomain(t, client, "acme.test")
	if claim.Token == "" || claim.VerifiedAt != nil {
		t.Fatalf("new claim = %+v, want a token and no verification", claim)
	}
	if got := actions.ChallengeName(claim); got != "_hectic-challenge.acme.test" {
		t.Errorf("challenge name = %q", got)
	}
	if got := actions.ChallengeValue(claim); got != "hectic-verify="+claim.Token {
		t.Errorf("challenge value = %q", got)
	}
}

func TestClaimingADomainRejectsWhatIsNotOne(t *testing.T) {
	client := tests.New(t)
	workspace := client.Create(factories.Workspace)

	for _, input := range []string{"", ".", "localhost", "1.2.3.4", "10.1", "::1", "[::1]", "exa mple.com", "-acme.com", "acme-.com", "under_score.com", "a..com", "*.acme.com", "user@acme.com"} {
		if _, err := actions.ClaimDomain(client.Context(), &workspace, input); !errors.Is(err, actions.ErrInvalidDomain) {
			t.Errorf("%q: err = %v, want ErrInvalidDomain", input, err)
		}
	}
	client.AssertDatabaseCount("domain_claims", 0)
}

func TestAWorkspaceClaimsADomainOnce(t *testing.T) {
	client := tests.New(t)
	workspace := client.Create(factories.Workspace)

	if _, err := actions.ClaimDomain(client.Context(), &workspace, "acme.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := actions.ClaimDomain(client.Context(), &workspace, "ACME.test."); !errors.Is(err, actions.ErrDomainClaimed) {
		t.Fatalf("err = %v, want ErrDomainClaimed", err)
	}
}

func TestVerifyingADomainFindsItsRecord(t *testing.T) {
	client := tests.New(t)
	client.FreezeSecond()
	dns := fakeDNSFor(client)
	claim := claimDomain(t, client, "acme.test")

	if err := actions.VerifyDomain(client.Context(), claim); !errors.Is(err, actions.ErrRecordNotFound) {
		t.Fatalf("with no record: err = %v, want ErrRecordNotFound", err)
	}

	dns.records[actions.ChallengeName(claim)] = []string{"hectic-verify=someone-else", "hectic-verify=" + claim.Token + " ", "v=spf1 -all"}
	if err := actions.VerifyDomain(client.Context(), claim); !errors.Is(err, actions.ErrRecordNotFound) {
		t.Fatalf("with only other values: err = %v, want ErrRecordNotFound", err)
	}
	if reloadClaim(t, client, claim).VerifiedAt != nil {
		t.Fatal("claim verified without its record")
	}

	dns.publish(claim)
	if err := actions.VerifyDomain(client.Context(), claim); err != nil {
		t.Fatal(err)
	}
	got := reloadClaim(t, client, claim)
	if got.VerifiedAt == nil || !got.VerifiedAt.Equal(client.Now()) {
		t.Fatalf("verified_at = %v, want %v", got.VerifiedAt, client.Now())
	}
}

func TestVerifyingADomainReportsAResolverFailure(t *testing.T) {
	client := tests.New(t)
	dns := fakeDNSFor(client)
	claim := claimDomain(t, client, "acme.test")
	dns.down = true

	err := actions.VerifyDomain(client.Context(), claim)
	if err == nil || errors.Is(err, actions.ErrRecordNotFound) {
		t.Fatalf("err = %v, want the resolver's error", err)
	}
}

func TestOnlyOneWorkspaceVerifiesADomain(t *testing.T) {
	client := tests.New(t)
	dns := fakeDNSFor(client)
	first := claimDomain(t, client, "acme.test")
	second := claimDomain(t, client, "acme.test")
	dns.publish(first)
	dns.publish(second)

	if err := actions.VerifyDomain(client.Context(), first); err != nil {
		t.Fatal(err)
	}
	if err := actions.VerifyDomain(client.Context(), second); !errors.Is(err, actions.ErrDomainTaken) {
		t.Fatalf("second verify: err = %v, want ErrDomainTaken", err)
	}
	if reloadClaim(t, client, second).VerifiedAt != nil {
		t.Fatal("second claim verified")
	}

	third := client.Create(factories.Workspace)
	if _, err := actions.ClaimDomain(client.Context(), &third, "acme.test"); !errors.Is(err, actions.ErrDomainTaken) {
		t.Fatalf("new claim: err = %v, want ErrDomainTaken", err)
	}
}

func TestADomainWhoseRecordStaysGoneLapses(t *testing.T) {
	client := tests.New(t)
	client.FreezeSecond()
	dns := fakeDNSFor(client)
	claim := claimDomain(t, client, "acme.test")
	dns.publish(claim)
	if err := actions.VerifyDomain(client.Context(), claim); err != nil {
		t.Fatal(err)
	}
	recheck := func() *models.DomainClaim {
		t.Helper()
		if err := actions.RecheckDomains(client.Context()); err != nil {
			t.Fatal(err)
		}
		return reloadClaim(t, client, claim)
	}

	delete(dns.records, actions.ChallengeName(claim))
	missingSince := client.Now()
	got := recheck()
	if got.VerifiedAt == nil || got.FailingSince == nil || !got.FailingSince.Equal(missingSince) {
		t.Fatalf("first miss: %+v, want verified and failing since %v", got, missingSince)
	}

	client.Travel(2 * 24 * time.Hour)
	got = recheck()
	if got.VerifiedAt == nil || !got.FailingSince.Equal(missingSince) {
		t.Fatalf("after two days: %+v, want still verified, failing since %v", got, missingSince)
	}
	if !got.CheckedAt.Equal(client.Now()) {
		t.Errorf("checked_at = %v, want %v", got.CheckedAt, client.Now())
	}

	client.Travel(24 * time.Hour)
	got = recheck()
	if got.VerifiedAt != nil || got.FailingSince != nil {
		t.Fatalf("after three days: %+v, want unverified", got)
	}
}

func TestADomainWhoseRecordReturnsRecovers(t *testing.T) {
	client := tests.New(t)
	client.FreezeSecond()
	dns := fakeDNSFor(client)
	claim := claimDomain(t, client, "acme.test")
	dns.publish(claim)
	if err := actions.VerifyDomain(client.Context(), claim); err != nil {
		t.Fatal(err)
	}

	records := dns.records
	dns.records = map[string][]string{}
	if err := actions.RecheckDomains(client.Context()); err != nil {
		t.Fatal(err)
	}
	if reloadClaim(t, client, claim).FailingSince == nil {
		t.Fatal("want failing_since set while the record is gone")
	}

	client.Travel(2 * 24 * time.Hour)
	dns.records = records
	if err := actions.RecheckDomains(client.Context()); err != nil {
		t.Fatal(err)
	}
	got := reloadClaim(t, client, claim)
	if got.VerifiedAt == nil || got.FailingSince != nil {
		t.Fatalf("after the record returns: %+v, want verified and not failing", got)
	}
}

func TestAResolverFailureDoesNotCountAgainstADomain(t *testing.T) {
	client := tests.New(t)
	dns := fakeDNSFor(client)
	claim := claimDomain(t, client, "acme.test")
	dns.publish(claim)
	if err := actions.VerifyDomain(client.Context(), claim); err != nil {
		t.Fatal(err)
	}

	dns.down = true
	if err := actions.RecheckDomains(client.Context()); err == nil {
		t.Fatal("want the resolver's error")
	}
	got := reloadClaim(t, client, claim)
	if got.VerifiedAt == nil || got.FailingSince != nil {
		t.Fatalf("after a resolver failure: %+v, want verified and not failing", got)
	}
}
