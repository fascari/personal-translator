package desktop

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/fascari/personal-translator/internal/settings"
)

const (
	runningVersion = "0.1.0"
	newerVersion   = "0.2.0"
)

type (
	fakeInstaller struct {
		release     *updater.Release
		checkErr    error
		downloadErr error
		restartErr  error
		onDownload  func(ctx context.Context)
		staged      string

		checks    int
		downloads int
		restarts  int
	}

	updaterHost struct{}

	installerWithoutRestart struct {
		*updater.Updater

		restarts int
	}
)

func (f *fakeInstaller) Check(context.Context) (*updater.Release, error) {
	f.checks++
	return f.release, f.checkErr
}

func (f *fakeInstaller) DownloadAndInstall(ctx context.Context) error {
	f.downloads++
	if f.onDownload != nil {
		f.onDownload(ctx)
	}
	return f.downloadErr
}

func (f *fakeInstaller) DownloadedPath() string {
	return f.staged
}

func (f *fakeInstaller) Restart(context.Context) error {
	f.restarts++
	return f.restartErr
}

func (updaterHost) Emit(string, ...any) bool {
	return false
}

func (updaterHost) OnEvent(string, func(any)) func() {
	return func() {}
}

func (updaterHost) OpenWindow(updater.WindowOptions) updater.WindowHandle {
	return nil
}

func (updaterHost) Quit() {}

func (i *installerWithoutRestart) Restart(context.Context) error {
	i.restarts++
	return nil
}

func newerRelease() *updater.Release {
	return &updater.Release{Version: newerVersion}
}

func updatesWith(t *testing.T, installer updateInstaller, preferences settings.Store) (*UpdatesService, *[]UpdateDTO) {
	t.Helper()
	var shown []UpdateDTO
	var svc *UpdatesService
	svc = NewUpdatesService(t.Context(), UpdatesOptions{
		Version: runningVersion,
		Installer: func() updateInstaller {
			return installer
		},
		Preferences: preferences,
		ShowWindow:  func() {},
		Now:         time.Now,
		Logger:      slog.New(slog.DiscardHandler),
		Changed: func() {
			shown = append(shown, svc.State())
		},
	})
	return svc, &shown
}

func TestUpdatesService_CheckNow_ShouldSayWhatItFound(t *testing.T) {
	tests := []struct {
		name      string
		installer fakeInstaller
		want      UpdateDTO
	}{
		{
			name:      "should offer a newer version",
			installer: fakeInstaller{release: newerRelease()},
			want: UpdateDTO{
				Status:  "available",
				Version: newerVersion,
			},
		},
		{
			name: "should say that the app is current",
			want: UpdateDTO{
				Status:  "current",
				Version: runningVersion,
			},
		},
		{
			name:      "should say that the check failed",
			installer: fakeInstaller{checkErr: errors.New("offline")},
			want: UpdateDTO{
				Status:  "check_failed",
				Message: "The app could not check for updates. Try again in a moment.",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, shown := updatesWith(t, &tt.installer, settings.New(openDatabase(t)))

			svc.checkNow()

			require.Equal(t, []UpdateDTO{{Status: "checking"}, tt.want}, *shown)
			require.Zero(t, tt.installer.downloads)
		})
	}
}

func TestUpdatesService_CheckNow_ShouldBringTheMainWindowForward(t *testing.T) {
	native := &fakeWindow{isHidden: true}
	preferences := settings.New(openDatabase(t))
	svc := NewUpdatesService(t.Context(), UpdatesOptions{
		Version: runningVersion,
		Installer: func() updateInstaller {
			return &fakeInstaller{}
		},
		Preferences: preferences,
		ShowWindow:  mainWindowIn(preferences, native).show,
		Logger:      slog.New(slog.DiscardHandler),
		Changed:     func() {},
	})

	svc.checkNow()

	require.Equal(t, fakeWindow{
		shown:   1,
		focused: 1,
	}, *native)
}

func TestUpdatesService_ShouldCheckOnItsOwnOnlyWhenAllowed(t *testing.T) {
	tests := []struct {
		name       string
		version    string
		isOn       bool
		wantChecks []int
		want       UpdateDTO
	}{
		{
			name:       "should check at the start and once a day",
			version:    runningVersion,
			isOn:       true,
			wantChecks: []int{1, 1, 2},
			want: UpdateDTO{
				Status:  "available",
				Version: newerVersion,
			},
		},
		{
			name:       "should never check when turned off",
			version:    runningVersion,
			wantChecks: []int{0, 0, 0},
			want:       UpdateDTO{Status: "idle"},
		},
		{
			name:       "should never check in a build without a version",
			isOn:       true,
			wantChecks: []int{0, 0, 0},
			want:       UpdateDTO{Status: "idle"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			preferences := settings.New(openDatabase(t))
			require.NoError(t, preferences.SaveUpdateChecks(t.Context(), tt.isOn))
			synctest.Test(t, func(t *testing.T) {
				installer := &fakeInstaller{release: newerRelease()}
				svc, _ := updatesWith(t, installer, preferences)
				svc.version = tt.version
				var checks []int

				require.NoError(t, svc.ServiceStartup(t.Context(), application.ServiceOptions{}))
				for _, wait := range []time.Duration{0, 23 * time.Hour, 2 * time.Hour} {
					<-time.After(wait)
					synctest.Wait()
					svc.work.Lock()
					checks = append(checks, installer.checks)
					svc.work.Unlock()
				}
				svc.close()

				require.Equal(t, tt.wantChecks, checks)
				require.Equal(t, tt.want, svc.State())
				require.Zero(t, installer.downloads)
			})
		})
	}
}

func TestUpdatesService_CheckIfAllowed_ShouldStayQuietWithoutNews(t *testing.T) {
	tests := []struct {
		name      string
		installer fakeInstaller
	}{
		{
			name: "should say nothing when the app is current",
		},
		{
			name:      "should say nothing when it is offline",
			installer: fakeInstaller{checkErr: errors.New("offline")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, shown := updatesWith(t, &tt.installer, settings.New(openDatabase(t)))

			svc.checkIfAllowed()

			require.Equal(t, 1, tt.installer.checks)
			require.Empty(t, *shown)
		})
	}
}

func TestUpdatesService_Install_ShouldRestartOnlyWithAGoodDownload(t *testing.T) {
	installing := UpdateDTO{
		Status:  "installing",
		Version: newerVersion,
	}
	failed := UpdateDTO{
		Status:  "install_failed",
		Version: newerVersion,
		Message: "Version 0.2.0 could not be installed. Try again, or download it from GitHub.",
	}

	tests := []struct {
		name         string
		installer    fakeInstaller
		wantRestarts int
		want         []UpdateDTO
	}{
		{
			name:         "should restart into the new version",
			installer:    fakeInstaller{release: newerRelease()},
			wantRestarts: 1,
			want:         []UpdateDTO{installing},
		},
		{
			name: "should not restart after a failed download",
			installer: fakeInstaller{
				release:     newerRelease(),
				downloadErr: errors.New("digest mismatch"),
			},
			want: []UpdateDTO{installing, failed},
		},
		{
			name: "should say that the restart failed",
			installer: fakeInstaller{
				release:    newerRelease(),
				restartErr: errors.New("no helper"),
			},
			wantRestarts: 1,
			want:         []UpdateDTO{installing, failed},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, shown := updatesWith(t, &tt.installer, settings.New(openDatabase(t)))
			svc.checkNow()
			*shown = nil

			svc.Install()

			require.Equal(t, tt.want, *shown)
			require.Equal(t, 1, tt.installer.downloads)
			require.Equal(t, tt.wantRestarts, tt.installer.restarts)
		})
	}
}

func TestUpdatesService_Install_ShouldTryAgainAfterAFailure(t *testing.T) {
	installer := &fakeInstaller{
		release:     newerRelease(),
		downloadErr: errors.New("offline"),
	}
	svc, _ := updatesWith(t, installer, settings.New(openDatabase(t)))
	svc.checkNow()
	svc.Install()
	installer.downloadErr = nil

	svc.Install()

	require.Equal(t, 2, installer.downloads)
	require.Equal(t, 1, installer.restarts)
}

func TestUpdatesService_Install_ShouldDoNothingWithoutAnOffer(t *testing.T) {
	installer := &fakeInstaller{}
	svc, _ := updatesWith(t, installer, settings.New(openDatabase(t)))

	svc.Install()
	svc.checkNow()
	svc.Install()

	require.Zero(t, installer.downloads)
}

func TestUpdatesService_ShouldLeaveAnInstallationInProgressAlone(t *testing.T) {
	var svc *UpdatesService
	installer := &fakeInstaller{release: newerRelease()}
	installer.onDownload = func(context.Context) {
		svc.Dismiss()
		svc.checkNow()
		svc.Install()
	}
	svc, _ = updatesWith(t, installer, settings.New(openDatabase(t)))
	svc.checkNow()

	svc.Install()

	require.Equal(t, UpdateDTO{
		Status:  "installing",
		Version: newerVersion,
	}, svc.State())
	require.Equal(t, 1, installer.checks)
	require.Equal(t, 1, installer.downloads)
}

func TestUpdatesService_Dismiss_ShouldHideTheOffer(t *testing.T) {
	svc, _ := updatesWith(t, &fakeInstaller{release: newerRelease()}, settings.New(openDatabase(t)))
	svc.checkNow()

	svc.Dismiss()

	require.Equal(t, UpdateDTO{Status: "idle"}, svc.State())
}

func TestUpdatesService_Close_ShouldWaitForTheDownloadToStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var hasStopped bool
		installer := &fakeInstaller{
			release:     newerRelease(),
			downloadErr: context.Canceled,
			onDownload: func(ctx context.Context) {
				<-ctx.Done()
				hasStopped = true
			},
		}
		svc, shown := updatesWith(t, installer, settings.Store{})
		svc.checkNow()
		*shown = nil
		go svc.Install()
		synctest.Wait()

		svc.close()

		require.True(t, hasStopped)
		synctest.Wait()
		require.Equal(t, []UpdateDTO{{
			Status:  "installing",
			Version: newerVersion,
		}}, *shown)
		require.Zero(t, installer.restarts)
	})
}

func zippedApp(t *testing.T) []byte {
	t.Helper()
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	file, err := writer.Create("Personal Translator.app/Contents/MacOS/personal-translator")
	require.NoError(t, err)
	_, err = file.Write([]byte("new version"))
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	return archive.Bytes()
}

func releaseServer(t *testing.T, served []byte, sum [sha256.Size]byte) string {
	t.Helper()
	const zipName = "PersonalTranslator-0.2.0.zip"
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	answer := func(body []byte) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			if _, err := w.Write(body); err != nil {
				t.Error(err)
			}
		}
	}
	latest, err := json.Marshal(map[string]any{
		"tag_name": "v" + newerVersion,
		"assets": []map[string]any{
			{
				"name": "SHA256SUMS",
				"url":  server.URL + "/sums",
			},
			{
				"name": zipName,
				"url":  server.URL + "/zip",
			},
		},
	})
	require.NoError(t, err)
	mux.HandleFunc("GET /repos/fascari/personal-translator/releases/latest", answer(latest))
	mux.HandleFunc("GET /sums", answer([]byte(hex.EncodeToString(sum[:])+"  "+zipName+"\n")))
	mux.HandleFunc("GET /zip", answer(served))
	return server.URL
}

func stagedUpdates(t *testing.T) []string {
	t.Helper()
	self, err := os.Executable()
	require.NoError(t, err)
	staged, err := filepath.Glob(filepath.Join(filepath.Dir(self), "wails-update-*"))
	require.NoError(t, err)
	t.Cleanup(func() {
		for _, dir := range staged {
			require.NoError(t, os.RemoveAll(dir))
		}
	})
	return staged
}

func TestUpdatesService_Install_ShouldInstallOnlyThePublishedZip(t *testing.T) {
	published := zippedApp(t)

	tests := []struct {
		name         string
		served       []byte
		want         UpdateDTO
		wantRestarts int
		wantStaged   int
	}{
		{
			name:   "should install the published one",
			served: published,
			want: UpdateDTO{
				Status:  "installing",
				Version: newerVersion,
			},
			wantRestarts: 1,
			wantStaged:   1,
		},
		{
			name:   "should leave nothing behind from a changed one",
			served: append(bytes.Clone(published), 0),
			want: UpdateDTO{
				Status:  "install_failed",
				Version: newerVersion,
				Message: "Version 0.2.0 could not be installed. Try again, or download it from GitHub.",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wails := updater.New(updaterHost{})
			require.NoError(t, startUpdater(wails, Options{
				Version:      runningVersion,
				UpdateServer: releaseServer(t, tt.served, sha256.Sum256(published)),
			}))
			installer := &installerWithoutRestart{Updater: wails}
			svc, _ := updatesWith(t, installer, settings.New(openDatabase(t)))
			svc.checkNow()
			require.Equal(t, UpdateDTO{
				Status:  "available",
				Version: newerVersion,
			}, svc.State())

			svc.Install()

			require.Equal(t, tt.want, svc.State())
			require.Equal(t, tt.wantRestarts, installer.restarts)
			require.Len(t, stagedUpdates(t), tt.wantStaged)
		})
	}
}

func TestUpdatesService_ShouldCheckAfterADayAsleep(t *testing.T) {
	preferences := settings.New(openDatabase(t))
	synctest.Test(t, func(t *testing.T) {
		installer := &fakeInstaller{}
		svc, _ := updatesWith(t, installer, preferences)
		var asleep atomic.Int64
		svc.now = func() time.Time {
			return time.Now().Add(time.Duration(asleep.Load()))
		}
		require.NoError(t, svc.ServiceStartup(t.Context(), application.ServiceOptions{}))
		synctest.Wait()

		svc.work.Lock()
		before := installer.checks
		asleep.Store(int64(24 * time.Hour))
		svc.work.Unlock()
		<-time.After(61 * time.Minute)
		synctest.Wait()
		svc.close()

		require.Equal(t, 1, before)
		require.Equal(t, 2, installer.checks)
	})
}

func TestUpdatesService_CheckIfAllowed_ShouldNotCheckWithoutPermission(t *testing.T) {
	t.Run("should not check when the setting cannot be read", func(t *testing.T) {
		db := openDatabase(t)
		_, err := db.ExecContext(t.Context(), `DROP TABLE settings`)
		require.NoError(t, err)
		installer := &fakeInstaller{}
		svc, _ := updatesWith(t, installer, settings.New(db))

		svc.checkIfAllowed()

		require.Zero(t, installer.checks)
	})
	t.Run("should not check during an installation", func(t *testing.T) {
		installer := &fakeInstaller{}
		svc, _ := updatesWith(t, installer, settings.New(openDatabase(t)))
		svc.state = UpdateDTO{
			Status:  "installing",
			Version: newerVersion,
		}

		svc.checkIfAllowed()

		require.Zero(t, installer.checks)
	})
}

func TestUpdatesService_Install_ShouldCleanUpWhenTheAppQuitsWhileUnpacking(t *testing.T) {
	staged := filepath.Join(t.TempDir(), "wails-update-1")
	require.NoError(t, os.Mkdir(staged, 0o700))
	var svc *UpdatesService
	installer := &fakeInstaller{
		release: newerRelease(),
		staged:  filepath.Join(staged, "Personal Translator.app"),
	}
	installer.onDownload = func(context.Context) {
		svc.cancel()
	}
	svc, _ = updatesWith(t, installer, settings.New(openDatabase(t)))
	svc.checkNow()

	svc.Install()

	require.Zero(t, installer.restarts)
	require.NoDirExists(t, staged)
}
