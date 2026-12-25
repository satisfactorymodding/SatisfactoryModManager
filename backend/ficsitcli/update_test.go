package ficsitcli

import (
	"context"
	"testing"

	"github.com/satisfactorymodding/ficsit-cli/cli"
	resolver "github.com/satisfactorymodding/ficsit-resolver"
)

type mockProvider map[string][]resolver.ModVersion

func (m mockProvider) ModVersionsWithDependencies(_ context.Context, modID string) ([]resolver.ModVersion, error) {
	return m[modID], nil
}

func (m mockProvider) GetModName(_ context.Context, modReference string) (*resolver.ModName, error) {
	return &resolver.ModName{ID: modReference, ModReference: modReference, Name: modReference}, nil
}

func modVersions(versions ...string) []resolver.ModVersion {
	result := make([]resolver.ModVersion, 0, len(versions))
	for _, version := range versions {
		result = append(result, resolver.ModVersion{Version: version, GameVersion: ">=1"})
	}
	return result
}

func TestResolveLatest(t *testing.T) {
	tests := []struct {
		name       string
		versions   []resolver.ModVersion
		current    string
		latest     string
		constraint string
	}{
		{"release to newer release", modVersions("1.2.0", "1.3.0"), "1.2.0", "1.3.0", ">=0.0.0"},
		{"release is not updated to prerelease", modVersions("1.3.0", "1.4.0-pre1"), "1.3.0", "1.3.0", ">=0.0.0"},
		{"prerelease is not downgraded to older release", modVersions("1.3.0", "1.4.0-pre1"), "1.4.0-pre1", "1.4.0-pre1", ">=1.4.0-pre1"},
		{"prerelease to newer prerelease", modVersions("1.3.0", "1.4.0-pre1", "1.4.0-pre2"), "1.4.0-pre1", "1.4.0-pre2", ">=1.4.0-pre1"},
		{"prerelease to its release", modVersions("1.3.0", "1.4.0-pre1", "1.4.0"), "1.4.0-pre1", "1.4.0", ">=1.4.0-pre1"},
		{"prerelease that no longer exists", modVersions("1.3.0"), "1.4.0-pre1", "1.3.0", ">=0.0.0"},
		{
			"prerelease incompatible with the game version",
			append(modVersions("1.3.0"), resolver.ModVersion{Version: "1.4.0-pre1", GameVersion: ">=200"}),
			"1.4.0-pre1", "1.3.0", ">=0.0.0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := resolver.NewDependencyResolver(mockProvider{
				"Mod":   tt.versions,
				"Other": modVersions("1.0.0", "2.0.0"),
			})
			profile := &cli.Profile{Mods: map[string]cli.ProfileMod{
				"Mod":   {Enabled: true, Version: tt.current},
				"Other": {Enabled: true, Version: "1.0.0"},
			}}
			current := resolver.NewLockfile()
			current.Mods["Mod"] = resolver.LockedMod{Version: tt.current}
			current.Mods["Other"] = resolver.LockedMod{Version: "1.0.0"}

			updateProfile, latest, err := resolveLatest(res, profile, current, 100)
			if err != nil {
				t.Fatal(err)
			}

			if got := latest.Mods["Mod"].Version; got != tt.latest {
				t.Errorf("expected latest version %s, got %s", tt.latest, got)
			}
			if got := updateProfile.Mods["Mod"].Version; got != tt.constraint {
				t.Errorf("expected constraint %s, got %s", tt.constraint, got)
			}
			if got := latest.Mods["Other"].Version; got != "2.0.0" {
				t.Errorf("expected the other mod to be updated to 2.0.0, got %s", got)
			}
		})
	}
}
