package ficsitcli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/satisfactorymodding/SatisfactoryModManager/backend/installfinders/common"
)

func TestLocalInstallationInfo(t *testing.T) {
	installPath := t.TempDir()
	versionPath := filepath.Join(installPath, "Engine", "Binaries", "Win64", "FactoryGameSteam-Win64-Shipping.version")
	if err := os.MkdirAll(filepath.Dir(versionPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(installPath, "FactoryGameSteam.exe"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(versionPath, []byte(`{"Changelist":520140,"BranchName":"++FactoryGame+rel-main-1.2.6"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	info, err := localInstallationInfo(installPath)
	if err != nil {
		t.Fatalf("localInstallationInfo() error = %v", err)
	}
	if info.Path != installPath {
		t.Errorf("Path = %q, want %q", info.Path, installPath)
	}
	if info.Version != 520140 {
		t.Errorf("Version = %d, want 520140", info.Version)
	}
	if info.Type != common.InstallTypeWindowsClient {
		t.Errorf("Type = %q, want %q", info.Type, common.InstallTypeWindowsClient)
	}
	if info.Location != common.LocationTypeLocal {
		t.Errorf("Location = %q, want %q", info.Location, common.LocationTypeLocal)
	}
	if info.Branch != common.BranchStable {
		t.Errorf("Branch = %q, want %q", info.Branch, common.BranchStable)
	}
	if info.Launcher != "Custom folder" {
		t.Errorf("Launcher = %q, want %q", info.Launcher, "Custom folder")
	}
}

func TestLocalInstallationInfoDetectsExperimentalBranch(t *testing.T) {
	installPath := t.TempDir()
	versionPath := filepath.Join(installPath, "Engine", "Binaries", "Win64", "FactoryGameSteam-Win64-Shipping.version")
	if err := os.MkdirAll(filepath.Dir(versionPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(installPath, "FactoryGameSteam.exe"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(versionPath, []byte(`{"Changelist":520140,"BranchName":"++FactoryGame+exp-main-1.2.6"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	info, err := localInstallationInfo(installPath)
	if err != nil {
		t.Fatalf("localInstallationInfo() error = %v", err)
	}
	if info.Branch != common.BranchExperimental {
		t.Errorf("Branch = %q, want %q", info.Branch, common.BranchExperimental)
	}
}

func TestLocalInstallationInfoRejectsInvalidFolder(t *testing.T) {
	if _, err := localInstallationInfo(t.TempDir()); err == nil {
		t.Fatal("localInstallationInfo() succeeded for a folder without a Satisfactory installation")
	}
}

func TestLocalInstallationInfoRejectsEmptyPath(t *testing.T) {
	if _, err := localInstallationInfo(" "); err == nil {
		t.Fatal("localInstallationInfo() succeeded for an empty path")
	}
}
