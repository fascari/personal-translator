package update

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/updater"
)

const (
	zipContent = "zip content"
	zipName    = "PersonalTranslator-0.2.0.zip"
)

var (
	//go:embed testdata
	testdata embed.FS
)

type (
	fakeGitHub struct {
		t       *testing.T
		sums    string
		release func(document string) string
	}
)

func (f fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	server := url.URL{
		Scheme: "http",
		Host:   r.Host,
	}
	bodies := map[string]string{
		"/repos/fascari/personal-translator/releases/latest": f.latest(server.String()),
		"/assets/sums": f.sums,
		"/assets/zip":  zipContent,
	}
	body, ok := bodies[r.URL.Path]
	if !ok {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	_, err := w.Write([]byte(body))
	if err != nil {
		f.t.Error(err)
	}
}

func (f fakeGitHub) latest(server string) string {
	document, err := testdata.ReadFile("testdata/release.json")
	if err != nil {
		f.t.Error(err)
	}
	served := strings.ReplaceAll(string(document), "SERVER", server)
	if f.release == nil {
		return served
	}
	return f.release(served)
}

func sumOf(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func sourceFor(t *testing.T, github http.Handler) (*Source, string) {
	t.Helper()
	server := httptest.NewServer(github)
	t.Cleanup(server.Close)
	source, err := New(server.URL)
	require.NoError(t, err)
	return source, server.URL
}

func runningVersion(version string) updater.CheckRequest {
	return updater.CheckRequest{
		CurrentVersion: version,
		Platform:       "darwin",
		Arch:           "arm64",
	}
}

func TestSource_ShouldDeliverTheZipOfANewerRelease(t *testing.T) {
	source, server := sourceFor(t, fakeGitHub{
		t:    t,
		sums: sumOf("dmg") + "  PersonalTranslator-0.2.0.dmg\n" + sumOf(zipContent) + "  " + zipName + "\n",
	})

	found, err := source.Check(t.Context(), runningVersion("0.1.0"))
	require.NoError(t, err)
	require.NotNil(t, found)
	var downloaded bytes.Buffer
	err = source.Download(t.Context(), found, &downloaded, func(int64, int64) {})

	require.NoError(t, err)
	require.Equal(t, zipContent, downloaded.String())
	sum := sha256.Sum256([]byte(zipContent))
	require.Equal(t, &updater.Release{
		Version:     "0.2.0",
		Channel:     "stable",
		Name:        "0.2.0",
		Notes:       "Notes",
		PublishedAt: time.Date(2026, time.December, 29, 12, 0, 0, 0, time.UTC),
		Artifact: updater.Artifact{
			Filename: zipName,
			Filetype: "zip",
			Size:     11,
			Platform: "darwin",
			Arch:     "arm64",
		},
		Verification: &updater.Verification{
			DigestAlgo: "sha256",
			Digest:     sum[:],
		},
		Metadata: map[string]any{
			"github.asset.id":          int64(3),
			"github.asset.contentType": "application/zip",
			"github.asset.url":         server + "/assets/zip",
			"github.release.tag":       "v0.2.0",
			"github.release.htmlURL":   "https://example.com/releases/v0.2.0",
		},
	}, found)
}

func TestSource_Check_ShouldFindNothingWhenTheAppIsCurrent(t *testing.T) {
	tests := []struct {
		name    string
		running string
	}{
		{
			name:    "should ignore the running version",
			running: "0.2.0",
		},
		{
			name:    "should ignore an older version",
			running: "0.10.0",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source, _ := sourceFor(t, fakeGitHub{t: t})

			found, err := source.Check(t.Context(), runningVersion(tt.running))

			require.NoError(t, err)
			require.Nil(t, found)
		})
	}
}

func TestSource_Check_ShouldRefuseAReleaseItCannotVerify(t *testing.T) {
	tests := []struct {
		name    string
		sums    string
		release func(document string) string
	}{
		{
			name: "should refuse a release with no checksum file",
			release: func(document string) string {
				return strings.ReplaceAll(document, "SHA256SUMS", "notes.txt")
			},
		},
		{
			name: "should refuse a checksum file that leaves the ZIP out",
			sums: sumOf("dmg") + "  PersonalTranslator-0.2.0.dmg\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source, _ := sourceFor(t, fakeGitHub{
				t:       t,
				sums:    tt.sums,
				release: tt.release,
			})

			found, err := source.Check(t.Context(), runningVersion("0.1.0"))

			require.ErrorIs(t, err, ErrNoChecksum)
			require.Nil(t, found)
		})
	}
}

func TestSource_Check_ShouldFailWhenGitHubFails(t *testing.T) {
	source, _ := sourceFor(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))

	found, err := source.Check(t.Context(), runningVersion("0.1.0"))

	require.ErrorContains(t, err, "403")
	require.Nil(t, found)
}
