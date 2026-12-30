package update

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

const (
	repository   = "fascari/personal-translator"
	checksumFile = "SHA256SUMS"
	zipPrefix    = "PersonalTranslator-"

	checkTimeout    = 30 * time.Second
	downloadTimeout = 15 * time.Minute
)

var (
	_ updater.Provider = (*Source)(nil)
)

type (
	Source struct {
		github *github.Provider
	}
)

func New(server string) (*Source, error) {
	provider, err := github.New(github.Config{
		Repository:    repository,
		BaseURL:       server,
		AssetMatcher:  findZip,
		ChecksumAsset: checksumFile,
		// Has no timeout of its own, because the default of 30 seconds would cut a slow download.
		HTTPClient: &http.Client{},
	})
	if err != nil {
		return nil, err
	}
	return &Source{github: provider}, nil
}

func (s *Source) Name() string {
	return s.github.Name()
}

func (s *Source) Check(ctx context.Context, req updater.CheckRequest) (*updater.Release, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	release, err := s.github.Check(ctx, req)
	if err != nil || release == nil {
		return nil, err
	}
	// Refused here, because the updater installs a release without a checksum unverified.
	if release.Verification == nil {
		return nil, fmt.Errorf("checking release %s: %w", release.Version, ErrNoChecksum)
	}
	return release, nil
}

func (s *Source) Download(ctx context.Context, release *updater.Release, dst io.Writer, onProgress func(written, total int64)) error {
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()

	return s.github.Download(ctx, release, dst, onProgress)
}

func findZip(_ updater.CheckRequest, assets []github.ReleaseAsset) int {
	return slices.IndexFunc(assets, func(asset github.ReleaseAsset) bool {
		return strings.HasPrefix(asset.Name, zipPrefix) && strings.HasSuffix(asset.Name, ".zip")
	})
}
