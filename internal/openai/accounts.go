package openai

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
)

type (
	Record struct {
		ID          string
		ExternalID  string
		Label       string
		NeedsSignIn bool
		Metadata    json.RawMessage
	}

	Records interface {
		Save(ctx context.Context, r Record) error
		Fetch(ctx context.Context, id string) (Record, error)
		List(ctx context.Context) ([]Record, error)
	}

	Secrets interface {
		Save(id string, secret []byte) error
		Fetch(id string) ([]byte, error)
		Delete(id string) error
	}

	Account struct {
		ConnectionID     string
		Label            string
		Email            string
		PlanUsageEnabled bool
		NeedsSignIn      bool
		WelcomePending   bool
	}

	Accounts struct {
		records Records
		secrets Secrets
	}

	accountMetadata struct {
		ClientID            string `json:"client_id"`
		Subject             string `json:"sub"`
		Email               string `json:"email,omitempty"`
		Name                string `json:"name,omitempty"`
		PlanUsageEnabled    bool   `json:"plan_usage_enabled"`
		WelcomeAcknowledged bool   `json:"welcome_acknowledged"`
		SignedOut           bool   `json:"signed_out,omitempty"`
	}

	credentials struct {
		ClientID          string    `json:"client_id"`
		Subject           string    `json:"sub"`
		Identity          string    `json:"identity"`
		Access            string    `json:"access"`
		Refresh           string    `json:"refresh"`
		Type              string    `json:"type"`
		Scopes            []string  `json:"scopes"`
		ExpiresAt         time.Time `json:"expires_at"`
		EarliestRefreshAt time.Time `json:"earliest_refresh_at,omitzero"`
		SavedAt           time.Time `json:"saved_at"`
	}

	grant struct {
		email       string
		name        string
		credentials credentials
	}

	savedAccount struct {
		record   Record
		metadata accountMetadata
	}
)

func NewAccounts(records Records, secrets Secrets) *Accounts {
	return &Accounts{
		records: records,
		secrets: secrets,
	}
}

func (a *Accounts) List(ctx context.Context) ([]Account, error) {
	saved, err := a.saved(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing ChatGPT accounts: %w", err)
	}

	var accounts []Account
	for _, s := range saved {
		if !s.metadata.SignedOut {
			accounts = append(accounts, s.account())
		}
	}
	return accounts, nil
}

func (a *Accounts) saved(ctx context.Context) ([]savedAccount, error) {
	records, err := a.records.List(ctx)
	if err != nil {
		return nil, err
	}

	saved := make([]savedAccount, 0, len(records))
	for _, record := range records {
		s, err := newSavedAccount(record)
		if err != nil {
			return nil, err
		}
		saved = append(saved, s)
	}
	return saved, nil
}

func (a *Accounts) account(ctx context.Context, id string) (savedAccount, error) {
	record, err := a.records.Fetch(ctx, id)
	if err != nil {
		return savedAccount{}, err
	}
	return newSavedAccount(record)
}

func (a *Accounts) current(ctx context.Context) (savedAccount, error) {
	saved, err := a.saved(ctx)
	if err != nil {
		return savedAccount{}, fmt.Errorf("reading the saved account: %w", err)
	}
	if len(saved) == 0 {
		return savedAccount{}, errNoAccount
	}
	return saved[0], nil
}

func (a *Accounts) save(ctx context.Context, previous savedAccount, g grant) (Account, error) {
	creds := g.credentials
	next := savedAccount{
		record: Record{
			ID:         cmp.Or(previous.record.ID, rand.Text()),
			ExternalID: creds.ClientID + "|" + creds.Subject,
			Label:      cmp.Or(g.email, g.name, "ChatGPT account"),
		},
		metadata: accountMetadata{
			ClientID:            creds.ClientID,
			Subject:             creds.Subject,
			Email:               g.email,
			Name:                g.name,
			PlanUsageEnabled:    creds.allowPlanUsage(),
			WelcomeAcknowledged: previous.metadata.WelcomeAcknowledged,
		},
	}
	id := next.record.ID

	replaced, err := a.secrets.Fetch(id)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return Account{}, fmt.Errorf("reading the credentials of account %s: %w", id, err)
	}
	if err := a.saveCredentials(id, creds); err != nil {
		return Account{}, err
	}
	if err := a.saveRecord(ctx, next); err != nil {
		return Account{}, errors.Join(
			fmt.Errorf("saving account %s: %w", id, err),
			a.restoreSecret(id, replaced),
		)
	}
	return next.account(), nil
}

func (a *Accounts) restoreSecret(id string, replaced []byte) error {
	restore := func() error {
		return a.secrets.Save(id, replaced)
	}
	if replaced == nil {
		restore = func() error {
			return a.secrets.Delete(id)
		}
	}
	if err := restore(); err != nil {
		return fmt.Errorf("restoring the credentials of account %s: %w", id, err)
	}
	return nil
}

func (a *Accounts) saveRecord(ctx context.Context, s savedAccount) error {
	metadata, err := json.Marshal(s.metadata)
	if err != nil {
		return fmt.Errorf("encoding metadata: %w", err)
	}
	s.record.Metadata = metadata
	return a.records.Save(ctx, s.record)
}

func (a *Accounts) saveCredentials(id string, creds credentials) error {
	secret, err := json.Marshal(creds)
	if err != nil {
		return fmt.Errorf("encoding the credentials of account %s: %w", id, err)
	}
	if err := a.secrets.Save(id, secret); err != nil {
		return fmt.Errorf("saving the credentials of account %s: %w", id, err)
	}
	return nil
}

func (a *Accounts) requireSignIn(ctx context.Context, s savedAccount) error {
	s.record.NeedsSignIn = true
	if err := a.saveRecord(ctx, s); err != nil {
		return fmt.Errorf("marking account %s for a sign-in: %w", s.record.ID, err)
	}
	return nil
}

func (a *Accounts) signOut(ctx context.Context, s savedAccount) error {
	signedOut := s
	signedOut.metadata.SignedOut = true
	if err := a.requireSignIn(ctx, signedOut); err != nil {
		return err
	}
	if err := a.secrets.Delete(s.record.ID); err != nil {
		return errors.Join(
			fmt.Errorf("deleting the credentials of account %s: %w", s.record.ID, err),
			a.saveRecord(ctx, s),
		)
	}
	return nil
}

func (a *Accounts) credentials(id string) (credentials, error) {
	creds, err := a.storedCredentials(id)
	if err != nil {
		return credentials{}, err
	}
	if creds.Access == "" {
		return credentials{}, fmt.Errorf("reading the credentials of account %s: %w", id, errCorruptCredentials)
	}
	return creds, nil
}

// storedCredentials drops the decoding error, because its text can quote the secret.
func (a *Accounts) storedCredentials(id string) (credentials, error) {
	secret, err := a.secrets.Fetch(id)
	if err != nil {
		return credentials{}, fmt.Errorf("reading the credentials of account %s: %w", id, err)
	}
	var creds credentials
	if json.Unmarshal(secret, &creds) != nil {
		return credentials{}, fmt.Errorf("reading the credentials of account %s: %w", id, errCorruptCredentials)
	}
	return creds, nil
}

func (a *Accounts) idTokenHint(s savedAccount) (string, error) {
	if s.isEmpty() {
		return "", nil
	}
	creds, err := a.storedCredentials(s.record.ID)
	if err != nil && !needsSignIn(err) {
		return "", err
	}
	return creds.Identity, nil
}

func needsSignIn(err error) bool {
	return errors.Is(err, ErrNotFound) || errors.Is(err, errCorruptCredentials)
}

func (c credentials) allowPlanUsage() bool {
	return c.Refresh != "" && slices.Contains(c.Scopes, planUsageScope)
}

func (c credentials) expired(now time.Time) bool {
	return !now.Before(c.ExpiresAt)
}

func (c credentials) refreshDue(now time.Time) bool {
	if c.expired(now) {
		return true
	}
	return !now.Before(c.ExpiresAt.Add(-refreshMargin)) && !now.Before(c.EarliestRefreshAt)
}

func (c credentials) withoutTokens() credentials {
	return credentials{
		ClientID: c.ClientID,
		Subject:  c.Subject,
		Identity: c.Identity,
		SavedAt:  c.SavedAt,
	}
}

func newSavedAccount(r Record) (savedAccount, error) {
	var metadata accountMetadata
	if err := json.Unmarshal(r.Metadata, &metadata); err != nil {
		return savedAccount{}, fmt.Errorf("reading the metadata of account %s: %w", r.ID, err)
	}
	return savedAccount{
		record:   r,
		metadata: metadata,
	}, nil
}

func (s savedAccount) isEmpty() bool {
	return s.record.ID == ""
}

func (s savedAccount) account() Account {
	return Account{
		ConnectionID:     s.record.ID,
		Label:            s.record.Label,
		Email:            s.metadata.Email,
		PlanUsageEnabled: s.metadata.PlanUsageEnabled,
		NeedsSignIn:      s.record.NeedsSignIn,
		WelcomePending:   !s.record.NeedsSignIn && s.metadata.PlanUsageEnabled && !s.metadata.WelcomeAcknowledged,
	}
}
