package installfinders

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/satisfactorymodding/SatisfactoryModManager/backend/installfinders/common"
)

// InstallationFromExecutable validates a manually selected Windows game client.
func InstallationFromExecutable(executablePath string) (*common.Installation, error) {
	if runtime.GOOS != "windows" {
		return nil, fmt.Errorf("manual game installations are only supported on Windows")
	}
	if executablePath == "" {
		return nil, fmt.Errorf("select a Satisfactory game executable")
	}
	switch strings.ToLower(filepath.Base(executablePath)) {
	case "factorygamesteam.exe", "factorygameegs.exe", "factorygame.exe":
	default:
		return nil, fmt.Errorf("select FactoryGameSteam.exe, FactoryGameEGS.exe, or FactoryGame.exe from the game directory")
	}
	executablePath, err := filepath.Abs(executablePath)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve executable path: %w", err)
	}
	info, err := os.Stat(executablePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read game executable: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("game executable must be a regular file")
	}
	gamePath := filepath.Dir(executablePath)
	installType, version, savedPath, err := common.GetGameInfo(gamePath, common.NativePlatform())
	if err != nil {
		return nil, fmt.Errorf("invalid Satisfactory installation: %w", err)
	}
	if installType != common.InstallTypeWindowsClient {
		return nil, fmt.Errorf("select a Satisfactory game client, not a dedicated server")
	}
	return &common.Installation{
		Path:       gamePath,
		Version:    version,
		Type:       installType,
		Location:   common.LocationTypeLocal,
		Branch:     common.BranchStable,
		Launcher:   "Manual",
		LaunchPath: []string{executablePath},
		SavedPath:  savedPath,
	}, nil
}

// mergeManualInstallations keeps launcher-discovered metadata when paths overlap.
func mergeManualInstallations(installs []*common.Installation, executables []string) ([]*common.Installation, []error) {
	var findErrors []error
	for _, executable := range executables {
		gamePath := filepath.Dir(executable)
		found := false
		for _, install := range installs {
			if common.OsPathEqual(install.Path, gamePath) {
				found = true
				break
			}
		}
		if found {
			continue
		}
		install, err := InstallationFromExecutable(executable)
		if err != nil {
			findErrors = append(findErrors, common.InstallFindError{Path: gamePath, Inner: err})
			continue
		}
		installs = append(installs, install)
	}
	return installs, findErrors
}
