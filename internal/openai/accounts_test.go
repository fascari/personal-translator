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

type memoryRecords struct {
	records []Record
	saveErr error
}

type memorySecrets struct {
	secrets    map[string][]byte
	fetchErr   error
	saveErr    error
	beforeSave func()
}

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

	accounts, err := NewAccounts(h.records, h.secrets, h.clock).List(t.Context())

	require.NoError(t, err)
	require.Equal(t, []Account{signedIn}, accounts)
	require.False(t, accounts[0].NeedsSignIn)
}

func TestAccounts_List_ShouldAskForSignInWithoutUsableTokens(t *testing.T) {
	tests := []struct {
		name  string
		spoil func(h *harness, id string) error
	}{
		{
			name: "should ask when the tokens are gone",
			spoil: func(h *harness, id string) error {
				return h.secrets.Delete(id)
			},
		},
		{
			name: "should ask when the tokens cannot be decoded",
			spoil: func(h *harness, id string) error {
				return h.secrets.Save(id, []byte("not json"))
			},
		},
		{
			name: "should ask when there is no access token",
			spoil: func(h *harness, id string) error {
				return h.secrets.Save(id, []byte("{}"))
			},
		},
		{
			name: "should ask when the record says so",
			spoil: func(h *harness, _ string) error {
				h.records.records[0].NeedsSignIn = true
				return nil
			},
		},
		{
			name: "should ask when the access token has expired",
			spoil: func(h *harness, _ string) error {
				h.now = fixedNow.Add(time.Hour)
				return nil
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, newRegistration())
			signedIn, err := h.signIn()
			require.NoError(t, err)
			require.NoError(t, tt.spoil(h, signedIn.ConnectionID))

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
		})
	}
}

func TestAccounts_AccessToken_ShouldRefuseAnUnusableAccount(t *testing.T) {
	noPlanUsage := newRegistration()
	noPlanUsage.scope = "openid profile email offline_access resource.invoke"

	tests := []struct {
		name     string
		scenario scenario
		spoil    func(h *harness, id string)
		wantErr  error
	}{
		{
			name:     "should ask for a sign-in when the token has expired",
			scenario: newRegistration(),
			spoil: func(h *harness, _ string) {
				h.now = fixedNow.Add(time.Hour)
			},
			wantErr: ErrSignInRequired,
		},
		{
			name:     "should ask for a sign-in when the token is gone",
			scenario: newRegistration(),
			spoil: func(h *harness, id string) {
				require.NoError(h.t, h.secrets.Delete(id))
			},
			wantErr: ErrSignInRequired,
		},
		{
			name:     "should ask for a sign-in when the record says so",
			scenario: newRegistration(),
			spoil: func(h *harness, _ string) {
				h.records.records[0].NeedsSignIn = true
			},
			wantErr: ErrSignInRequired,
		},
		{
			name:     "should report a locked keychain as it is",
			scenario: newRegistration(),
			spoil: func(h *harness, _ string) {
				h.secrets.fetchErr = errSecrets
			},
			wantErr: errSecrets,
		},
		{
			name:     "should not use a plan the user did not share",
			scenario: noPlanUsage,
			spoil:    func(*harness, string) {},
			wantErr:  ErrPlanUsageOff,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, tt.scenario)
			signedIn, err := h.signIn()
			require.NoError(t, err)
			tt.spoil(h, signedIn.ConnectionID)

			token, err := h.accounts.accessToken(t.Context())

			require.ErrorIs(t, err, tt.wantErr)
			require.Empty(t, token)
		})
	}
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

func TestAccounts_AcknowledgeWelcome_ShouldShowTheWelcomeOnlyOnce(t *testing.T) {
	h := newHarness(t, newRegistration())
	signedIn, err := h.signIn()
	require.NoError(t, err)
	require.True(t, signedIn.WelcomePending)

	require.NoError(t, h.accounts.AcknowledgeWelcome(t.Context(), signedIn.ConnectionID))
	afterAck, err := h.accounts.List(t.Context())
	require.NoError(t, err)
	h.fake.set(scenario{})
	again, err := h.signIn()
	require.NoError(t, err)

	signedIn.WelcomePending = false
	require.Equal(t, []Account{signedIn}, afterAck)
	require.Equal(t, signedIn, again)
}

func TestAccounts_AcknowledgeWelcome_ShouldRejectAnUnknownConnection(t *testing.T) {
	h := newHarness(t, newRegistration())

	err := h.accounts.AcknowledgeWelcome(t.Context(), "missing")

	require.ErrorIs(t, err, ErrNotFound)
}

func TestAccounts_ShouldReportSecretsThatCannotBeRead(t *testing.T) {
	h := newHarness(t, newRegistration())
	_, err := h.signIn()
	require.NoError(t, err)
	h.secrets.fetchErr = errSecrets

	_, listErr := h.accounts.List(t.Context())
	_, signInErr := h.signIn()

	require.ErrorIs(t, listErr, errSecrets)
	require.ErrorIs(t, signInErr, errSecrets)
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
