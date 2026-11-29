package ficsitcli

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/satisfactorymodding/ficsit-cli/cli"

	"github.com/satisfactorymodding/SatisfactoryModManager/backend/installfinders"
	"github.com/satisfactorymodding/SatisfactoryModManager/backend/installfinders/common"
	"github.com/satisfactorymodding/SatisfactoryModManager/backend/settings"
)

func (f *ficsitCLI) findLocalInstallation(path string) *cli.Installation {
	for _, installation := range f.ficsitCli.Installations.Installations {
		if filepath.IsAbs(installation.Path) && common.OsPathEqual(filepath.Clean(installation.Path), filepath.Clean(path)) {
			return installation
		}
	}
	return nil
}

// AddLocalInstallation remembers a game executable and returns its installation key.
// Selection uses the existing SelectInstall flow after registration succeeds.
func (f *ficsitCLI) AddLocalInstallation(executablePath string) (string, error) {
	if !f.actionMutex.TryLock() {
		return "", fmt.Errorf("another operation in progress")
	}
	defer f.actionMutex.Unlock()
	if f.isGameRunning {
		return "", fmt.Errorf("close the game before adding an installation")
	}
	metadata, err := installfinders.InstallationFromExecutable(executablePath)
	if err != nil {
		return "", err
	}

	previousInstalls := slices.Clone(f.ficsitCli.Installations.Installations)
	installation := f.findLocalInstallation(metadata.Path)
	if installation == nil {
		installation, err = f.ficsitCli.Installations.AddInstallation(f.ficsitCli, metadata.Path, f.GetFallbackProfile())
		if err != nil {
			return "", fmt.Errorf("failed to add installation: %w", err)
		}
	}
	if err := f.ficsitCli.Installations.Save(); err != nil {
		f.ficsitCli.Installations.Installations = previousInstalls
		return "", fmt.Errorf("failed to save installations: %w", err)
	}

	previousManual := settings.Settings.ManualInstallations
	manual := make([]string, 0, len(previousManual)+1)
	for _, executable := range previousManual {
		if !common.OsPathEqual(filepath.Dir(executable), metadata.Path) {
			manual = append(manual, executable)
		}
	}
	manual = append(manual, metadata.LaunchPath[0])
	settings.Settings.ManualInstallations = manual
	if err := settings.SaveSettings(); err != nil {
		settings.Settings.ManualInstallations = previousManual
		f.ficsitCli.Installations.Installations = previousInstalls
		rollbackErr := f.ficsitCli.Installations.Save()
		return "", fmt.Errorf("failed to save manual installation: %w", errors.Join(err, rollbackErr))
	}

	metadata.Path = installation.Path
	if existing, ok := f.installationMetadata.Load(installation.Path); !ok || existing.State != InstallStateValid || existing.Info == nil || existing.Info.Launcher == "Manual" {
		f.installationMetadata.Store(installation.Path, installationMetadata{
			State: InstallStateValid,
			Info:  metadata,
		})
	}
	f.EmitGlobals()
	return installation.Path, nil
}
