package actions

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"golang.org/x/net/idna"

	"app/models"
	"app/services"
)

var (
	ErrInvalidDomain  = errors.New("isn't a domain name such as example.com")
	ErrDomainClaimed  = errors.New("this workspace has already claimed the domain")
	ErrDomainTaken    = errors.New("another workspace has verified the domain")
	ErrRecordNotFound = errors.New("the TXT record isn't published yet")
)

// domainLapseAfter is how long a verified claim's record may stay missing,
// so a DNS change that briefly drops it doesn't cost the workspace its domain.
const domainLapseAfter = 3 * 24 * time.Hour

// NormalizeDomain returns domain in the ASCII form claims are stored and
// matched in, or ErrInvalidDomain.
func NormalizeDomain(domain string) (string, error) {
	domain = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(domain)), ".")
	if net.ParseIP(domain) != nil {
		return "", ErrInvalidDomain
	}
	ascii, err := idna.Lookup.ToASCII(domain)
	if err != nil || len(ascii) > 253 {
		return "", ErrInvalidDomain
	}
	labels := strings.Split(ascii, ".")
	if len(labels) < 2 {
		return "", ErrInvalidDomain
	}
	for _, label := range labels {
		if !validLabel(label) {
			return "", ErrInvalidDomain
		}
	}
	// An all-digit top label is an IPv4 address in a short form, such as 10.1.
	if strings.Trim(labels[len(labels)-1], "0123456789") == "" {
		return "", ErrInvalidDomain
	}
	return ascii, nil
}

func validLabel(label string) bool {
	if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
		return false
	}
	for _, c := range label {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

// ChallengeName is the DNS name a workspace publishes its claim's TXT record at.
func ChallengeName(claim *models.DomainClaim) string {
	return "_hectic-challenge." + claim.Domain
}

// ChallengeValue is the TXT record value that proves the claim.
func ChallengeValue(claim *models.DomainClaim) string {
	return "hectic-verify=" + claim.Token
}

// ClaimDomain starts workspace's claim to domain. It counts once VerifyDomain
// finds the claim's record.
func ClaimDomain(ctx context.Context, workspace *models.Workspace, domain string) (*models.DomainClaim, error) {
	domain, err := NormalizeDomain(domain)
	if err != nil {
		return nil, err
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (*models.DomainClaim, error) {
		claims, err := model.Query[models.DomainClaim]().WhereEq("domain", domain).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, claim := range claims {
			if claim.WorkspaceID == workspace.ID {
				return nil, ErrDomainClaimed
			}
			if claim.VerifiedAt != nil {
				return nil, ErrDomainTaken
			}
		}

		claim := models.DomainClaim{WorkspaceID: workspace.ID, Domain: domain, Token: rand.Text()}
		if err := model.Create(ctx, &claim); err != nil {
			return nil, err
		}
		return &claim, nil
	})
}

// VerifyDomain looks up the claim's record and, when it's published, marks
// the claim verified.
func VerifyDomain(ctx context.Context, claim *models.DomainClaim) error {
	found, err := challengePublished(ctx, claim)
	if err != nil {
		return err
	}
	now := date.Now(ctx)
	if !found {
		return errors.Join(ErrRecordNotFound, model.Update(ctx, claim, db.Values{"checked_at": now}))
	}
	return markVerified(ctx, claim)
}

// VerifyDomainByHand verifies a claim without its record, for an instance
// admin who knows the workspace owns the domain, such as one on private DNS
// the install can't see.
func VerifyDomainByHand(ctx context.Context, claim *models.DomainClaim) error {
	return markVerified(ctx, claim)
}

// RevokeDomain takes a domain back from the workspace that verified it.
func RevokeDomain(ctx context.Context, claim *models.DomainClaim) error {
	return model.Update(ctx, claim, db.Values{"verified_at": nil, "failing_since": nil})
}

func markVerified(ctx context.Context, claim *models.DomainClaim) error {
	now := date.Now(ctx)
	return db.Transaction(ctx, func(ctx context.Context) error {
		taken, err := model.Query[models.DomainClaim]().
			WhereEq("domain", claim.Domain).
			Where("id", "!=", claim.ID).
			WhereNotNull("verified_at").
			Exists(ctx)
		if err != nil {
			return err
		}
		if taken {
			return ErrDomainTaken
		}

		values := db.Values{"failing_since": nil, "checked_at": now}
		if claim.VerifiedAt == nil {
			values["verified_at"] = now
		}
		return model.Update(ctx, claim, values)
	})
}

// RecheckDomains looks up each verified claim's record again. A claim whose
// record has been gone for three days stops counting; a resolver that fails
// to answer counts for nothing either way.
func RecheckDomains(ctx context.Context) error {
	claims, err := model.Query[models.DomainClaim]().WhereNotNull("verified_at").OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for i := range claims {
		if err := recheckDomain(ctx, &claims[i]); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", claims[i].Domain, err))
		}
	}
	return errors.Join(errs...)
}

func recheckDomain(ctx context.Context, claim *models.DomainClaim) error {
	found, err := challengePublished(ctx, claim)
	if err != nil {
		return err
	}
	now := date.Now(ctx)
	if found {
		return model.Update(ctx, claim, db.Values{"failing_since": nil, "checked_at": now})
	}

	failingSince := now
	if claim.FailingSince != nil {
		failingSince = *claim.FailingSince
	}
	if now.Sub(failingSince) < domainLapseAfter {
		return model.Update(ctx, claim, db.Values{"failing_since": failingSince, "checked_at": now})
	}

	slog.WarnContext(ctx, "Domain claim lapsed.", "claim", claim.ID, "workspace", claim.WorkspaceID, "domain", claim.Domain, "failing_since", failingSince)
	return model.Update(ctx, claim, db.Values{"verified_at": nil, "failing_since": nil, "checked_at": now})
}

// challengePublished reports whether the claim's record is published. Only
// a definite answer that it isn't returns false without an error.
func challengePublished(ctx context.Context, claim *models.DomainClaim) (bool, error) {
	values, err := services.From(ctx).LookupTXT(ctx, ChallengeName(claim))
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return slices.Contains(values, ChallengeValue(claim)), nil
}

// ProviderForEmail is the workspace whose verified domain the email is on, and
// the provider it signs people in with, or nils when no workspace has one
// turned on.
func ProviderForEmail(ctx context.Context, email string) (*models.Workspace, *models.IdentityProvider, error) {
	_, domain, ok := strings.Cut(email, "@")
	if !ok {
		return nil, nil, nil
	}
	domain, err := NormalizeDomain(domain)
	if err != nil {
		return nil, nil, nil
	}
	provider, err := model.Query[models.IdentityProvider]().
		WhereEq("enabled", true).
		WhereRaw("exists (select 1 from domain_claims c where c.workspace_id = identity_providers.workspace_id and c.domain = ? and c.verified_at is not null)", domain).
		First(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	workspace, err := model.Query[models.Workspace]().Find(ctx, provider.WorkspaceID)
	if err != nil {
		return nil, nil, err
	}
	return &workspace, &provider, nil
}
