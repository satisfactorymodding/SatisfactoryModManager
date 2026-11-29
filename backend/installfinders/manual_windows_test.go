package installfinders

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/satisfactorymodding/SatisfactoryModManager/backend/installfinders/common"
)

func manualGameFixture(t *testing.T, name string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "Game With Spaces")
	versionDir := filepath.Join(root, "Engine", "Binaries", "Win64")
	if err := os.MkdirAll(versionDir, 0o755); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(root, name)
	if err := os.WriteFile(executable, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	versionPath := filepath.Join(versionDir, strings.TrimSuffix(name, ".exe")+"-Win64-Shipping.version")
	if err := os.WriteFile(versionPath, []byte(`{"Changelist":502094}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return executable
}

func TestInstallationFromExecutable(t *testing.T) {
	for _, name := range []string{"FactoryGameSteam.exe", "FactoryGameEGS.exe", "FactoryGame.exe"} {
		t.Run(name, func(t *testing.T) {
			executable := manualGameFixture(t, name)
			install, err := InstallationFromExecutable(executable)
			if err != nil {
				t.Fatal(err)
			}
			if install.Path != filepath.Dir(executable) || install.Version != 502094 || install.Launcher != "Manual" ||
				install.Location != common.LocationTypeLocal || install.Type != common.InstallTypeWindowsClient ||
				install.Branch != common.BranchStable || len(install.LaunchPath) != 1 || install.LaunchPath[0] != executable || install.SavedPath == "" {
				t.Fatalf("unexpected metadata: %+v", install)
			}
		})
	}
}

func TestInstallationFromExecutableRejectsInvalidFiles(t *testing.T) {
	for _, scenario := range []string{"empty", "unrelated", "missing", "directory", "missing version", "malformed version"} {
		t.Run(scenario, func(t *testing.T) {
			executable := manualGameFixture(t, "FactoryGameSteam.exe")
			versionPath := filepath.Join(filepath.Dir(executable), "Engine", "Binaries", "Win64", "FactoryGameSteam-Win64-Shipping.version")
			switch scenario {
			case "empty":
				executable = ""
			case "unrelated":
				executable = filepath.Join(filepath.Dir(executable), "other.exe")
			case "missing", "directory":
				if err := os.Remove(executable); err != nil {
					t.Fatal(err)
				}
				if scenario == "directory" {
					if err := os.Mkdir(executable, 0o755); err != nil {
						t.Fatal(err)
					}
				}
			case "missing version":
				if err := os.Remove(versionPath); err != nil {
					t.Fatal(err)
				}
			case "malformed version":
				if err := os.WriteFile(versionPath, []byte("invalid JSON"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := InstallationFromExecutable(executable); err == nil {
				t.Fatal("expected invalid executable to be rejected")
			}
		})
	}
}

func TestMergeManualInstallations(t *testing.T) {
	executable := manualGameFixture(t, "FactoryGameSteam.exe")
	installs, errs := mergeManualInstallations(nil, []string{executable, strings.ToUpper(executable)})
	if len(errs) != 0 || len(installs) != 1 {
		t.Fatalf("duplicate manual installation: %v, %v", installs, errs)
	}
	automatic := &common.Installation{Path: filepath.Dir(executable), Launcher: "Steam", Branch: common.BranchExperimental, LaunchPath: []string{"steam://rungameid/526870"}}
	installs, errs = mergeManualInstallations([]*common.Installation{automatic}, []string{executable})
	if len(errs) != 0 || len(installs) != 1 || installs[0] != automatic {
		t.Fatalf("automatic launcher metadata was replaced: %v, %v", installs, errs)
	}
	missing := filepath.Join(t.TempDir(), "FactoryGameSteam.exe")
	installs, errs = mergeManualInstallations(nil, []string{missing, executable})
	var findErr common.InstallFindError
	if len(installs) != 1 || len(errs) != 1 || !errors.As(errs[0], &findErr) || findErr.Path != filepath.Dir(missing) {
		t.Fatalf("missing executable should not block valid installations: %v, %v", installs, errs)
	}
}

func TestSampleManualInstallation(t *testing.T) {
	executable := os.Getenv("SMM_TEST_GAME_EXECUTABLE")
	if executable == "" {
		t.Skip("set SMM_TEST_GAME_EXECUTABLE to validate a real installation without modifying it")
	}
	install, err := InstallationFromExecutable(executable)
	if err != nil {
		t.Fatal(err)
	}
	if install.Version != 502094 {
		t.Fatalf("expected sample build 502094, got %d", install.Version)
	}
}
