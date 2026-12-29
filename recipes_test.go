package version

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Each recipe a reader can copy: the make form ($(shell …), dollars doubled) and the shell form ($(…)).
var (
	makeRecipe  = regexp.MustCompile(`(?m)^(?:GIT_)?TREE_STATE := \$\(shell (.*)\)$`)
	shellRecipe = regexp.MustCompile(`(?m)go-version\.GitTreeState=\$\((.*git status.*)\)(?: \\)?$`)
)

// TestTreeStateRecipes runs every published tree-state recipe. "Git could not be asked" must read as unknown: a recipe
// that answers clean there makes a container build without .git/ claim what nobody checked (issues #1, #2).
func TestTreeStateRecipes(t *testing.T) {
	for _, tool := range []string{"git", "sh"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	recipes := map[string]string{}
	for file, want := range map[string]int{"Makefile": 1, "README.md": 2, "version.loader.go": 1} {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		for _, m := range makeRecipe.FindAllStringSubmatch(string(src), -1) {
			found++
			recipes[file+" (make)"] = strings.ReplaceAll(m[1], "$$", "$")
		}
		for _, m := range shellRecipe.FindAllStringSubmatch(string(src), -1) {
			found++
			recipes[file+" (shell)"] = m[1]
		}
		if found != want {
			t.Errorf("%s: %d tree-state recipes found, want %d", file, found, want)
		}
	}

	none, clean, dirty := t.TempDir(), t.TempDir(), t.TempDir()
	for _, dir := range []string{clean, dirty} {
		if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
			t.Fatalf("git init: %v: %s", err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(dirty, "new.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	for name, recipe := range recipes {
		for dir, want := range map[string]string{none: DefaultGitTreeState, clean: GitTreeStateClean, dirty: GitTreeStateDirty} {
			cmd := exec.Command("sh", "-c", recipe)
			cmd.Dir = dir
			// Stops git from finding a repository above the temporary directory.
			cmd.Env = append(os.Environ(), "GIT_CEILING_DIRECTORIES="+filepath.Dir(dir))
			out, err := cmd.Output()
			if got := strings.TrimSpace(string(out)); err != nil || got != want {
				t.Errorf("%s: got %q (%v), want %q", name, got, err, want)
			}
		}
	}
}
