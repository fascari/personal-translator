package openai

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

var (
	errRecords = errors.New("the database is full")
	errSecrets = errors.New("the keychain is locked")
)

type (
	memoryRecords struct {
		records []Record
		saveErr error
	}

	memorySecrets struct {
		secrets    map[string][]byte
		fetchErr   error
		saveErr    error
		deleteErr  error
		fetches    int
		beforeSave func()
	}
)

func (m *memoryRecords) Save(ctx context.Context, r Record) error {
	if err := errors.Join(ctx.Err(), m.saveErr); err != nil {
		return err
	}
	i := slices.IndexFunc(m.records, func(saved Record) bool {
		return saved.ID == r.ID
	})
	if i < 0 {
		m.records = append(m.records, r)
		return nil
	}
	m.records[i] = r
	return nil
}

func (m *memoryRecords) Fetch(_ context.Context, id string) (Record, error) {
	i := slices.IndexFunc(m.records, func(saved Record) bool {
		return saved.ID == id
	})
	if i < 0 {
		return Record{}, ErrNotFound
	}
	return m.records[i], nil
}

func (m *memoryRecords) List(context.Context) ([]Record, error) {
	return m.all(), nil
}

func (m *memoryRecords) all() []Record {
	return slices.Clone(m.records)
}

func (m *memorySecrets) Save(id string, secret []byte) error {
	if m.beforeSave != nil {
		m.beforeSave()
	}
	if m.saveErr != nil {
		return m.saveErr
	}
	if m.secrets == nil {
		m.secrets = make(map[string][]byte)
	}
	m.secrets[id] = slices.Clone(secret)
	return nil
}

func (m *memorySecrets) Fetch(id string) ([]byte, error) {
	m.fetches++
	if m.fetchErr != nil {
		return nil, m.fetchErr
	}
	secret, ok := m.secrets[id]
	if !ok {
		return nil, ErrNotFound
	}
	return slices.Clone(secret), nil
}

func (m *memorySecrets) Delete(id string) error {
	if m.deleteErr != nil {
		return m.deleteErr
	}
	delete(m.secrets, id)
	return nil
}

func (m *memorySecrets) all() map[string][]byte {
	return m.secrets
}

func TestAccounts_List_ShouldBeEmptyBeforeAnySignIn(t *testing.T) {
	h := newHarness(t, newRegistration())

	accounts, err := h.accounts.List(t.Context())

	require.NoError(t, err)
	require.Empty(t, accounts)
}

func TestAccounts_List_ShouldKeepTheSessionAfterARestart(t *testing.T) {
	h := newHarness(t, newRegistration())
	signedIn, err := h.signIn()
	require.NoError(t, err)

	accounts, err := NewAccounts(h.records, h.secrets).List(t.Context())

	require.NoError(t, err)
	require.Equal(t, []Account{signedIn}, accounts)
	require.False(t, accounts[0].NeedsSignIn)
}

func TestAccounts_List_ShouldNotReadTheKeychain(t *testing.T) {
	h := newHarness(t, newRegistration())
	signedIn, err := h.signIn()
	require.NoError(t, err)
	h.records.records[0].NeedsSignIn = true
	h.secrets.fetches = 0

	accounts, err := h.accounts.List(t.Context())

	require.NoError(t, err)
	require.Equal(t, []Account{
		{
			ConnectionID:     signedIn.ConnectionID,
			Label:            email001,
			Email:            email001,
			PlanUsageEnabled: true,
			NeedsSignIn:      true,
			WelcomePending:   false,
		},
	}, accounts)
	require.Zero(t, h.secrets.fetches)
}

func TestAuth_SignIn_ShouldStillHintTheAccountAfterTheTokenExpires(t *testing.T) {
	h := newHarness(t, newRegistration())
	_, err := h.signIn()
	require.NoError(t, err)
	firstIDToken := h.fake.lastIDToken()
	h.now = fixedNow.Add(time.Hour)

	h.fake.set(scenario{})
	_, err = h.signIn()

	require.NoError(t, err)
	require.Equal(t, firstIDToken, h.authorize.Get("id_token_hint"))
}

func TestAccounts_ShouldReportSecretsThatCannotBeRead(t *testing.T) {
	h := newHarness(t, newRegistration())
	_, err := h.signIn()
	require.NoError(t, err)
	h.secrets.fetchErr = errSecrets

	_, err = h.signIn()

	require.ErrorIs(t, err, errSecrets)
	require.Len(t, h.fake.requests(), 1)
}

func TestAccounts_ShouldReplaceAnUnreadableSecretOnSignIn(t *testing.T) {
	h := newHarness(t, newRegistration())
	signedIn, err := h.signIn()
	require.NoError(t, err)
	require.NoError(t, h.secrets.Save(signedIn.ConnectionID, []byte("not json")))

	h.fake.set(scenario{})
	again, err := h.signIn()

	require.NoError(t, err)
	require.Empty(t, h.authorize.Get("id_token_hint"))
	require.Equal(t, signedIn, again)
	require.Equal(t, "access_002", h.credentialsOf(again).Access)
}

func TestAccounts_ShouldSaveNothingWhenAWriteFails(t *testing.T) {
	tests := []struct {
		name    string
		fail    func(h *harness)
		wantErr error
	}{
		{
			name: "should save nothing when the secret fails",
			fail: func(h *harness) {
				h.secrets.saveErr = errSecrets
			},
			wantErr: errSecrets,
		},
		{
			name: "should save nothing when the record fails",
			fail: func(h *harness) {
				h.records.saveErr = errRecords
			},
			wantErr: errRecords,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, newRegistration())
			tt.fail(h)

			_, err := h.signIn()

			require.ErrorIs(t, err, tt.wantErr)
			h.requireNothingSaved()
		})
	}
}

func TestAccounts_ShouldKeepTheOldTokensWhenTheRecordFails(t *testing.T) {
	h := newHarness(t, newRegistration())
	signedIn, err := h.signIn()
	require.NoError(t, err)
	before := h.credentialsOf(signedIn)
	recordsBefore := h.records.all()
	h.records.saveErr = errRecords

	h.fake.set(scenario{})
	_, err = h.signIn()

	require.ErrorIs(t, err, errRecords)
	require.Equal(t, before, h.credentialsOf(signedIn))
	require.Equal(t, recordsBefore, h.records.all())
}

func TestAccounts_ShouldReportOldTokensThatCannotBeRestored(t *testing.T) {
	h := newHarness(t, newRegistration())
	_, err := h.signIn()
	require.NoError(t, err)
	h.records.saveErr = errRecords
	saves := 0
	h.secrets.beforeSave = func() {
		saves++
		if saves == 2 {
			h.secrets.saveErr = errSecrets
		}
	}

	h.fake.set(scenario{})
	_, err = h.signIn()

	require.ErrorIs(t, err, errRecords)
	require.ErrorIs(t, err, errSecrets)
}
