package ficsitcli

import (
	"errors"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/satisfactorymodding/ficsit-cli/cli/disk"
)

type pickerTestDisk struct {
	disk.Disk
	entries []disk.Entry
}

func (d pickerTestDisk) Exists(name string) (bool, error) {
	if filepath.Base(filepath.Dir(name)) == "satisfactory" {
		return filepath.Base(name) == factoryServerScript, nil
	}
	return false, fs.ErrPermission
}

func (d pickerTestDisk) ReadDir(string) ([]disk.Entry, error) {
	return d.entries, nil
}

type pickerTestEntry struct {
	name  string
	isDir bool
}

func (e pickerTestEntry) Name() string { return e.name }
func (e pickerTestEntry) IsDir() bool  { return e.isDir }

func TestTryPickRemoteDirectoryWithRestrictedStat(t *testing.T) {
	picker := serverPicker{disks: map[string]diskData{
		"remote": {disk: pickerTestDisk{entries: []disk.Entry{
			pickerTestEntry{name: "satisfactory", isDir: true},
		}}},
	}}

	result, err := picker.TryPick("remote", "/")
	if err != nil {
		t.Fatal(err)
	}
	if result.IsValidInstall || len(result.Items) != 1 ||
		result.Items[0].Path != "/satisfactory" || !result.Items[0].IsValidInstall {
		t.Fatalf("unexpected picker result: %+v", result)
	}

	picker.disks["remote"] = diskData{disk: pickerTestDisk{entries: []disk.Entry{
		pickerTestEntry{name: factoryServerScript},
	}}}
	if _, err := picker.TryPick("remote", "/"); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("expected permission error for a listed executable, got %v", err)
	}
}
