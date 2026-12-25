package ficsitcli

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/Masterminds/semver/v3"
	"github.com/satisfactorymodding/ficsit-cli/cli"
	resolver "github.com/satisfactorymodding/ficsit-resolver"
)

const anyVersion = ">=0.0.0"

type Update struct {
	Item           string `json:"item"`
	CurrentVersion string `json:"currentVersion"`
	NewVersion     string `json:"newVersion"`
}

func (f *ficsitCLI) CheckForUpdates() ([]Update, error) {
	selectedInstallation := f.GetSelectedInstall()

	if selectedInstallation == nil {
		return []Update{}, nil
	}
	l := slog.With(slog.String("task", "checkForUpdates"))

	currentLockfile, err := selectedInstallation.LockFile(f.ficsitCli)
	if err != nil {
		l.Error("failed to get current lockfile", slog.Any("error", err))
		return nil, fmt.Errorf("failed to get current lockfile: %w", err)
	}

	if currentLockfile == nil {
		return nil, nil
	}

	profile := f.GetProfile(selectedInstallation.Profile)

	res := resolver.NewDependencyResolver(f.ficsitCli.Provider)

	gameVersion, err := selectedInstallation.GetGameVersion(f.ficsitCli)
	if err != nil {
		l.Error("failed to get game version", slog.Any("error", err))
		return nil, fmt.Errorf("failed to get game version: %w", err)
	}

	_, newLockfile, err := resolveLatest(res, profile, currentLockfile, gameVersion)
	if err != nil {
		l.Error("failed to resolve dependencies", slog.Any("error", err))
		var solvingError resolver.DependencyResolverError
		if errors.As(err, &solvingError) {
			return nil, solvingError
		}
		return nil, err //nolint:wrapcheck
	}

	updates := []Update{}

	for modReference, newLockedMod := range newLockfile.Mods {
		if prevLockedMod, ok := currentLockfile.Mods[modReference]; ok {
			if newLockedMod.Version != prevLockedMod.Version {
				updates = append(updates, Update{
					Item:           modReference,
					CurrentVersion: prevLockedMod.Version,
					NewVersion:     newLockedMod.Version,
				})
			}
		}
	}

	return updates, nil
}

// resolveLatest resolves the latest versions of the mods in the profile.
// It returns the profile that was resolved, which has the version constraints that should be used when updating,
// and the resulting lockfile.
func resolveLatest(res resolver.DependencyResolver, profile *cli.Profile, currentLockfile *resolver.LockFile, gameVersion int) (*cli.Profile, *resolver.LockFile, error) {
	updateProfile := &cli.Profile{
		Name: "Update temp",
		Mods: make(map[string]cli.ProfileMod),
	}
	hasPrerelease := false
	for modReference, modData := range profile.Mods {
		version := anyVersion
		if currentLockfile != nil && isPrerelease(currentLockfile.Mods[modReference].Version) {
			// The resolver picks releases over prereleases, so allowing any version could pick a release older than the current prerelease
			version = ">=" + currentLockfile.Mods[modReference].Version
			hasPrerelease = true
		}
		updateProfile.Mods[modReference] = cli.ProfileMod{
			Enabled: modData.Enabled,
			Version: version,
		}
	}

	newLockfile, err := updateProfile.Resolve(res, nil, gameVersion)

	var solvingError resolver.DependencyResolverError
	if hasPrerelease && errors.As(err, &solvingError) {
		// A prerelease might no longer be usable (e.g. deleted, or incompatible with the game version).
		// Allow any version, so that it does not prevent finding updates for the entire profile
		for modReference, modData := range updateProfile.Mods {
			modData.Version = anyVersion
			updateProfile.Mods[modReference] = modData
		}
		newLockfile, err = updateProfile.Resolve(res, nil, gameVersion)
	}
	if err != nil {
		return nil, nil, err //nolint:wrapcheck
	}

	return updateProfile, newLockfile, nil
}

func isPrerelease(version string) bool {
	v, err := semver.NewVersion(version)
	return err == nil && v.Prerelease() != ""
}

func (f *ficsitCLI) UpdateMods(mods []string) error {
	return f.action(ActionUpdate, noItem, func(l *slog.Logger, taskUpdates chan<- taskUpdate) error {
		selectedInstallation := f.GetSelectedInstall()

		if selectedInstallation == nil {
			return fmt.Errorf("no installation selected")
		}

		currentLockfile, err := selectedInstallation.LockFile(f.ficsitCli)
		if err != nil {
			l.Error("failed to get current lockfile", slog.Any("error", err))
			return fmt.Errorf("failed to get current lockfile: %w", err)
		}

		gameVersion, err := selectedInstallation.GetGameVersion(f.ficsitCli)
		if err != nil {
			l.Error("failed to get game version", slog.Any("error", err))
			return fmt.Errorf("failed to get game version: %w", err)
		}

		profile := f.GetProfile(selectedInstallation.Profile)

		// Use the same constraints as the update check, so that the versions installed are the ones that were offered
		updateProfile, _, err := resolveLatest(resolver.NewDependencyResolver(f.ficsitCli.Provider), profile, currentLockfile, gameVersion)
		if err != nil {
			l.Error("failed to resolve dependencies", slog.Any("error", err))
			var solvingError resolver.DependencyResolverError
			if errors.As(err, &solvingError) {
				return solvingError
			}
			return err
		}

		for _, modReference := range mods {
			if _, ok := profile.Mods[modReference]; !ok {
				l.Warn("mod not found in profile", slog.String("mod", modReference))
				continue
			}
			profile.Mods[modReference] = cli.ProfileMod{
				Enabled: profile.Mods[modReference].Enabled,
				Version: updateProfile.Mods[modReference].Version,
			}
		}

		err = f.ficsitCli.Profiles.Save()
		if err != nil {
			l.Error("failed to save profile", slog.Any("error", err))
		}

		err = selectedInstallation.UpdateMods(f.ficsitCli, mods)
		if err != nil {
			l.Error("failed to update mods", slog.Any("error", err))
			var solvingError resolver.DependencyResolverError
			if errors.As(err, &solvingError) {
				return solvingError
			}
			return err //nolint:wrapcheck
		}

		err = f.apply(l, taskUpdates)
		if err != nil {
			l.Error("failed to validate installation", slog.Any("error", err))
			return err
		}

		return nil
	})
}
