package ficsitcli

import (
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"

	"github.com/satisfactorymodding/SatisfactoryModManager/backend/installfinders/common"
)

func localInstallationInfo(path string) (*common.Installation, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("installation path is empty")
	}

	absolutePath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve installation path: %w", err)
	}
	absolutePath = filepath.Clean(absolutePath)

	installType, version, savedPath, branch, err := common.GetGameInfoWithBranch(absolutePath, common.NativePlatform())
	if err != nil {
		return nil, fmt.Errorf("selected folder is not a supported Satisfactory installation: %w", err)
	}

	return &common.Installation{
		Path:      absolutePath,
		Version:   version,
		Type:      installType,
		Location:  common.LocationTypeLocal,
		Branch:    branch,
		Launcher:  "Custom folder",
		SavedPath: savedPath,
	}, nil
}

func (f *ficsitCLI) AddLocalInstallation(path string) error {
	info, err := localInstallationInfo(path)
	if err != nil {
		return err
	}

	for _, existing := range f.ficsitCli.Installations.Installations {
		if common.OsPathEqual(existing.Path, info.Path) {
			return fmt.Errorf("installation is already registered: %s", info.Path)
		}
	}

	installation, err := f.ficsitCli.Installations.AddInstallation(f.ficsitCli, info.Path, f.GetFallbackProfile())
	if err != nil {
		return fmt.Errorf("failed to add installation: %w", err)
	}

	previousSelection := f.ficsitCli.Installations.SelectedInstallation
	selectNewInstallation := !f.isValidInstall(previousSelection)
	if selectNewInstallation {
		f.ficsitCli.Installations.SelectedInstallation = installation.Path
	}

	if err := f.ficsitCli.Installations.Save(); err != nil {
		f.ficsitCli.Installations.SelectedInstallation = previousSelection
		if rollbackErr := f.ficsitCli.Installations.DeleteInstallation(installation.Path); rollbackErr != nil {
			slog.Error("failed to roll back installation after save failure", slog.String("path", installation.Path), slog.Any("error", rollbackErr))
		}
		return fmt.Errorf("failed to save installation: %w", err)
	}

	f.installationMetadata.Store(installation.Path, installationMetadata{
		State: InstallStateValid,
		Info:  info,
	})

	f.EmitGlobals()
	if selectNewInstallation {
		f.EmitModsChange()
	}

	return nil
}
