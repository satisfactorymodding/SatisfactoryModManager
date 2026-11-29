package ficsitcli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puzpuzpuz/xsync/v3"
	"github.com/satisfactorymodding/ficsit-cli/cli"
	"github.com/spf13/viper"

	"github.com/satisfactorymodding/SatisfactoryModManager/backend/installfinders/common"
	"github.com/satisfactorymodding/SatisfactoryModManager/backend/installfinders/launchers"
	"github.com/satisfactorymodding/SatisfactoryModManager/backend/settings"
)

func localInstallationFixture(t *testing.T) (*ficsitCLI, string) {
	t.Helper()
	previousSettings := *settings.Settings
	viper.Reset()
	t.Cleanup(func() {
		*settings.Settings = previousSettings
		viper.Reset()
	})
	settings.Settings.ManualInstallations = nil
	configDir := t.TempDir()
	viper.Set("local-dir", configDir)
	viper.Set("smm-local-dir", configDir)
	viper.Set("installations-file", "installations.json")
	root := filepath.Join(t.TempDir(), "Game With Spaces")
	versionDir := filepath.Join(root, "Engine", "Binaries", "Win64")
	if err := os.MkdirAll(versionDir, 0o755); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(root, "FactoryGameSteam.exe")
	if err := os.WriteFile(executable, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(versionDir, "FactoryGameSteam-Win64-Shipping.version"), []byte(`{"Changelist":502094}`), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &ficsitCLI{
		ficsitCli: &cli.GlobalContext{
			Installations: &cli.Installations{},
			Profiles:      &cli.Profiles{Profiles: map[string]*cli.Profile{cli.DefaultProfileName: {Name: cli.DefaultProfileName}}},
		},
		installationMetadata: xsync.NewMapOf[string, installationMetadata](),
	}
	return f, executable
}

func isolateInstallFinders(t *testing.T, finder common.InstallFinderFunc) {
	t.Helper()
	finders := launchers.GetInstallFinders()
	original := make(map[string]common.InstallFinderFunc, len(finders))
	for name, existing := range finders {
		original[name] = existing
		delete(finders, name)
	}
	finders["test"] = finder
	t.Cleanup(func() {
		clear(finders)
		for name, existing := range original {
			finders[name] = existing
		}
	})
}

func TestAddLocalInstallationPersistsAndRestores(t *testing.T) {
	f, executable := localInstallationFixture(t)
	path, err := f.AddLocalInstallation(executable)
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Dir(executable) || len(f.GetInstallations()) != 1 || len(f.GetRemoteInstallations()) != 0 || f.GetInstallation(path).Profile != cli.DefaultProfileName {
		t.Fatal("manual installation was not registered as a local game with the fallback profile")
	}
	// A different casing must return the original persisted key.
	duplicate, err := f.AddLocalInstallation(strings.ToUpper(executable))
	if err != nil || duplicate != path || len(f.GetInstallations()) != 1 || len(settings.Settings.ManualInstallations) != 1 {
		t.Fatalf("duplicate installation was not reused: %q, %v", duplicate, err)
	}
	data, err := os.ReadFile(filepath.Join(viper.GetString("local-dir"), "installations.json"))
	if err != nil {
		t.Fatal(err)
	}
	restored := &cli.Installations{}
	if err := json.Unmarshal(data, restored); err != nil {
		t.Fatal(err)
	}
	settings.Settings.ManualInstallations = nil
	if err := settings.LoadSettings(); err != nil {
		t.Fatal(err)
	}
	f.ficsitCli.Installations = restored
	f.installationMetadata = xsync.NewMapOf[string, installationMetadata]()
	isolateInstallFinders(t, func() ([]*common.Installation, []error) { return nil, nil })
	if err := f.initLocalInstallationsMetadata(); err != nil {
		t.Fatal(err)
	}
	meta, ok := f.installationMetadata.Load(path)
	if !ok || meta.State != InstallStateValid || meta.Info.Version != 502094 || meta.Info.Launcher != "Manual" {
		t.Fatalf("manual metadata not restored: %+v", meta)
	}
	if err := os.Remove(executable); err != nil {
		t.Fatal(err)
	}
	f.installationMetadata.Store(path, installationMetadata{State: InstallStateUnknown})
	if err := f.initLocalInstallationsMetadata(); err != nil {
		t.Fatal(err)
	}
	// The remote metadata pass must skip this invalid local entry.
	f.initRemoteServerInstallationsMetadata()
	meta, _ = f.installationMetadata.Load(path)
	if meta.State != InstallStateInvalid || len(f.GetRemoteInstallations()) != 0 || len(f.GetInvalidInstalls()) != 1 {
		t.Fatalf("missing local installation was not isolated: %+v", meta)
	}
}

func TestManualInstallationPreservesAutomaticMetadata(t *testing.T) {
	f, executable := localInstallationFixture(t)
	path := filepath.Dir(executable)
	automatic := &common.Installation{Path: path, Location: common.LocationTypeLocal, Launcher: "Steam", Branch: common.BranchExperimental, LaunchPath: []string{"steam://rungameid/526870"}}
	isolateInstallFinders(t, func() ([]*common.Installation, []error) { return []*common.Installation{automatic}, nil })
	if err := f.initLocalInstallationsMetadata(); err != nil {
		t.Fatal(err)
	}
	if _, err := f.AddLocalInstallation(executable); err != nil {
		t.Fatal(err)
	}
	if err := f.initLocalInstallationsMetadata(); err != nil {
		t.Fatal(err)
	}
	meta, _ := f.installationMetadata.Load(path)
	if meta.Info != automatic || len(f.GetInstallations()) != 1 {
		t.Fatalf("automatic metadata replaced: %+v", meta)
	}
}

func TestAddLocalInstallationPersistenceFailures(t *testing.T) {
	for _, failingFile := range []string{"installations.json", "settings.json"} {
		t.Run(failingFile, func(t *testing.T) {
			f, executable := localInstallationFixture(t)
			// A directory at the destination forces a real write failure on Windows.
			if err := os.Mkdir(filepath.Join(viper.GetString("local-dir"), failingFile), 0o755); err != nil {
				t.Fatal(err)
			}
			if _, err := f.AddLocalInstallation(executable); err == nil {
				t.Fatal("expected persistence failure")
			}
			if len(f.ficsitCli.Installations.Installations) != 0 || len(settings.Settings.ManualInstallations) != 0 || f.installationMetadata.Size() != 0 {
				t.Fatal("failed registration left a partial installation in memory")
			}
			if failingFile == "settings.json" {
				data, err := os.ReadFile(filepath.Join(viper.GetString("local-dir"), "installations.json"))
				if err != nil {
					t.Fatal(err)
				}
				var saved cli.Installations
				if err := json.Unmarshal(data, &saved); err != nil || len(saved.Installations) != 0 {
					t.Fatalf("failed registration remained on disk: %s, %v", data, err)
				}
			}
		})
	}
}

func TestAddLocalInstallationLockouts(t *testing.T) {
	f, executable := localInstallationFixture(t)
	f.actionMutex.Lock()
	_, err := f.AddLocalInstallation(executable)
	f.actionMutex.Unlock()
	if err == nil {
		t.Fatal("expected active-operation lockout")
	}
	f.isGameRunning = true
	if _, err := f.AddLocalInstallation(executable); err == nil {
		t.Fatal("expected running-game lockout")
	}
	if len(f.ficsitCli.Installations.Installations) != 0 {
		t.Fatal("blocked add mutated installations")
	}
}
