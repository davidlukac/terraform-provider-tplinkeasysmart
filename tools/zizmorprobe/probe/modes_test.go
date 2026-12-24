//go:build !windows

package probe

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// otherAccess is the permission bits of the group and of everyone else.
const otherAccess os.FileMode = 0o077

// requireOwnerOnly fails the test for each path that is missing or that gives the group or others any access.
func requireOwnerOnly(t *testing.T, paths ...string) {
	t.Helper()
	for _, path := range paths {
		info, err := os.Lstat(path)
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		if info.Mode().Perm()&otherAccess != 0 {
			t.Errorf("%s has mode %04o, want no access for the group and others", path, info.Mode().Perm())
		}
	}
}

// Everything the program creates in its scratch directory is for its owner only: a scratch tree and its
// files, the directory of the stub, the files the stub records, and the directory of each run's record.
func TestScratchFilesAndDirectoriesAreOwnerOnly(t *testing.T) {
	for _, tc := range []struct {
		name string
		made func(t *testing.T) []string
	}{
		{name: "a file of a tree and the directories made for it", made: func(t *testing.T) []string {
			t.Helper()
			tr := newTree(t)
			mustWrite(t, tr, "a/b/c.txt", "x")
			return []string{tr.path("a"), tr.path("a/b"), tr.path("a/b/c.txt")}
		}},
		{name: "a file of a tree that is replaced", made: func(t *testing.T) []string {
			t.Helper()
			tr := newTree(t)
			mustWrite(t, tr, "c.txt", "one")
			if err := tr.replace("c.txt", "one", "two"); err != nil {
				t.Fatal(err)
			}
			return []string{tr.path("c.txt")}
		}},
		{name: "a directory of a tree", made: func(t *testing.T) []string {
			t.Helper()
			tr := newTree(t)
			if err := tr.mkdir("d/e"); err != nil {
				t.Fatal(err)
			}
			return []string{tr.path("d"), tr.path("d/e")}
		}},
		{name: "a directory of a copied tree", made: func(t *testing.T) []string {
			t.Helper()
			src := tree{dir: t.TempDir()}
			mustWrite(t, src, "a/b/c.txt", "x")
			dst := filepath.Join(t.TempDir(), "copy")
			if err := copyDir(src.dir, dst); err != nil {
				t.Fatal(err)
			}
			return []string{dst, filepath.Join(dst, "a"), filepath.Join(dst, "a", "b")}
		}},
		{name: "the directory of the stub", made: func(t *testing.T) []string {
			t.Helper()
			dir := filepath.Join(t.TempDir(), "stub")
			if err := installStub(dir, "/bin/probe"); err != nil {
				t.Fatal(err)
			}
			return []string{dir}
		}},
		{name: "the files the stub records", made: func(t *testing.T) []string {
			t.Helper()
			dir := t.TempDir()
			env, _, errOut := stubEnvironment(map[string]string{stubOutVar: dir}, []string{"A=1"})
			if status := runStub([]string{"--offline"}, env); status != exitOK {
				t.Fatalf("status %d: %s", status, errOut)
			}
			return []string{filepath.Join(dir, recordedArgs), filepath.Join(dir, recordedEnv)}
		}},
		{name: "the directories of a stub run", made: func(t *testing.T) []string {
			t.Helper()
			// The harness removes the trees when the case is done, so the modes are read while the script runs.
			var h *harness
			ran := false
			script := func(_ int, c call) (string, int, error) {
				ran = true
				for _, e := range c.env {
					if record, ok := strings.CutPrefix(e, stubOutVar+"="); ok {
						requireOwnerOnly(t, record)
					}
				}
				requireOwnerOnly(t, c.args[0], h.stubDir())
				writeRecord(t, c.env, []string{"--offline"}, []string{"A=1"})
				return "", 0, nil
			}
			env, _, _ := testEnvironment(t, nil, &fakeRunner{script: script})
			var err error
			if h, err = newHarness(env, repoRoot, "13", "/bin/probe"); err != nil {
				t.Fatal(err)
			}
			defer h.close()
			if _, err := h.execute(context.Background(), probeCase{name: "c", stub: true, want: passes}); err != nil {
				t.Fatal(err)
			}
			if !ran {
				t.Fatal("the script did not run")
			}
			return nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requireOwnerOnly(t, tc.made(t)...)
		})
	}
}

// The modes are not one more way for the probes to depend on the umask or on the checkout: the constants
// themselves are owner-only.
func TestModeConstantsAreOwnerOnly(t *testing.T) {
	for _, tc := range []struct {
		name string
		mode os.FileMode
	}{
		{name: "fileMode", mode: fileMode},
		{name: "dirMode", mode: dirMode},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.mode&otherAccess != 0 {
				t.Errorf("%s = %04o, want no access for the group and others", tc.name, tc.mode)
			}
		})
	}
}
