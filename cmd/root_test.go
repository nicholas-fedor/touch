/*
Copyright © 2025 Nicholas Fedor <nick@nickfedor.com>

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <http://www.gnu.org/licenses/>.
*/

// Package cmd handles the command-line interface for the touch tool using the Cobra library.
// It defines the root command and delegates execution logic to separate files for modularity.
package cmd

import (
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/touch/internal/core"
	"github.com/nicholas-fedor/touch/internal/filesystem"
	"github.com/nicholas-fedor/touch/internal/filesystem/mocks"
	"github.com/nicholas-fedor/touch/internal/version"
)

func TestRootCmd(t *testing.T) {
	if rootCmd.Use != "touch [flags] file..." {
		t.Errorf("rootCmd.Use = %q, want %q", rootCmd.Use, "touch [flags] file...")
	}

	SetVersionInfo("v0.0.1", "abc123", "2025-05-07T00:00:00Z")

	expectedVersion := "v0.0.1 (Built on 2025-05-07T00:00:00Z from Git SHA abc123)"
	if rootCmd.Version != expectedVersion {
		t.Errorf("rootCmd.Version = %q, want %q", rootCmd.Version, expectedVersion)
	}

	if rootCmd.Short == "" || rootCmd.Long == "" {
		t.Errorf("rootCmd Short or Long description is empty")
	}
}

func TestSetVersionInfo(t *testing.T) {
	SetVersionInfo("v1.0.0", "abcdef", "2025-07-13T14:30:00Z")

	expected := "v1.0.0 (Built on 2025-07-13T14:30:00Z from Git SHA abcdef)"
	if rootCmd.Version != expected {
		t.Errorf("rootCmd.Version = %q, want %q", rootCmd.Version, expected)
	}
}

// TestExecute covers the exit code and stderr output of each way the root command can finish.
func TestExecute(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		mockFSSetup func(*mocks.MockFS)
		wantExit    int
		wantStderr  string
		wantUsage   bool
	}{
		{
			name:        "missing operands show usage",
			args:        []string{},
			mockFSSetup: nil,
			wantExit:    1,
			wantStderr:  "Error: missing operands\n",
			wantUsage:   true,
		},
		{
			name:        "invalid time argument shows usage",
			args:        []string{"--time", "invalid"},
			mockFSSetup: nil,
			wantExit:    1,
			wantStderr:  "Error: invalid time argument\n",
			wantUsage:   true,
		},
		{
			name:        "unknown flag shows only the error",
			args:        []string{"--unknown"},
			mockFSSetup: nil,
			wantExit:    1,
			wantStderr:  "Error: unknown flag: --unknown\n",
			wantUsage:   false,
		},
		{
			name: "existing file succeeds",
			args: []string{"testfile.txt"},
			mockFSSetup: func(m *mocks.MockFS) {
				m.On("Stat", "testfile.txt").Return(&mockFileInfo{mod: time.Now()}, nil)
				m.On("Chtimes", "testfile.txt", mock.AnythingOfType("time.Time"), mock.AnythingOfType("time.Time")).
					Return(nil)
			},
			wantExit:   0,
			wantStderr: "",
			wantUsage:  false,
		},
		{
			name: "failed file shows only its own error",
			args: []string{"errorfile.txt"},
			mockFSSetup: func(m *mocks.MockFS) {
				m.On("Stat", "errorfile.txt").Return(nil, os.ErrPermission)
			},
			wantExit:   1,
			wantStderr: "touch: \"errorfile.txt\": stat file errorfile.txt: permission denied\n",
			wantUsage:  false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockFS := mocks.NewMockFS(t)
			if tt.mockFSSetup != nil {
				tt.mockFSSetup(mockFS)
			}

			exitCode, stderr := runExecute(t, mockFS, tt.args)

			// The flag library owns the usage layout, so the expected text comes from the command itself.
			wantStderr := tt.wantStderr
			if tt.wantUsage {
				wantStderr += rootCmd.UsageString()
			}

			assert.Equal(t, tt.wantExit, exitCode)
			assert.Equal(t, wantStderr, stderr)
		})
	}
}

// runExecute runs Execute with the given arguments and file system.
// It returns the exit code and everything written to stderr.
// The root command and the package globals are restored when the test ends.
func runExecute(t *testing.T, fs filesystem.FS, args []string) (int, string) {
	t.Helper()

	reader, writer, err := os.Pipe()
	require.NoError(t, err)

	origFS, origExit, origStderr := filesystem.Default, ExitFunc, os.Stderr

	t.Cleanup(func() {
		filesystem.Default, ExitFunc, os.Stderr = origFS, origExit, origStderr

		rootCmd.SetArgs(nil)
		// Parsed flag values stay on the command and would leak into the next test.
		rootCmd.Flags().VisitAll(func(flag *pflag.Flag) {
			require.NoError(t, flag.Value.Set(flag.DefValue))
			flag.Changed = false
		})
	})

	exitCode := 0
	filesystem.Default = fs
	ExitFunc = func(code int) { exitCode = code }
	os.Stderr = writer

	rootCmd.SetArgs(args)
	Execute()

	require.NoError(t, writer.Close())

	stderr, err := io.ReadAll(reader)
	require.NoError(t, err)

	return exitCode, string(stderr)
}

func TestVersionFromBuildInfo(t *testing.T) {
	info := version.GetVersionInfo()

	if info.Version == "unknown" {
		t.Logf("No build info found; ensure tests run in a module with version tags")
	} else if !strings.HasPrefix(info.Version, "v") {
		t.Errorf("Version = %q, want prefix 'v'", info.Version)
	}
}

// mockFileInfo is a simple mock for os.FileInfo in tests.
type mockFileInfo struct {
	mod core.Time
}

func (m mockFileInfo) Name() string       { return "" }
func (m mockFileInfo) Size() int64        { return 0 }
func (m mockFileInfo) Mode() os.FileMode  { return 0 }
func (m mockFileInfo) ModTime() core.Time { return m.mod }
func (m mockFileInfo) IsDir() bool        { return false }
func (m mockFileInfo) Sys() any           { return nil }
