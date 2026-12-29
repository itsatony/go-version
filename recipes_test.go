package version

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	// makeRecipe is a make variable that computes the tree state, however it is assigned.
	makeRecipe = regexp.MustCompile(`(?m)^[ \t]*((?:GIT_)?TREE_STATE)[ \t]*[:?+]*=[ \t]*(.*)$`)
	// stampedValue is what a published build command stamps; a trailing line continuation or closing quote is not part of it.
	stampedValue = regexp.MustCompile(`(?m)go-version\.GitTreeState=(.*?)(?: \\|")?$`)
)

// TestTreeStateRecipes runs every tree-state recipe we publish, make's with make. "Git could not be asked" must read as
// unknown: a recipe that answers clean there makes a container build without .git/ claim what nobody checked (issues
// #1, #2). A stamped value that is neither a recipe nor the make variable (a fixed "clean") fails too.
func TestTreeStateRecipes(t *testing.T) {
	for _, tool := range []string{"git", "sh", "make"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	type recipe struct {
		name string
		args []string
	}
	var recipes []recipe
	for _, file := range []string{"Makefile", "README.md", "version.loader.go"} {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		before, variables := len(recipes), map[string]bool{}
		for _, m := range makeRecipe.FindAllStringSubmatch(string(src), -1) {
			variables["$("+m[1]+")"] = true
			mk := filepath.Join(t.TempDir(), "Makefile")
			if err := os.WriteFile(mk, []byte(strings.TrimSpace(m[0])+"\nall:\n\t@echo $("+m[1]+")\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			recipes = append(recipes, recipe{file + ": " + m[0], []string{"make", "-s", "-f", mk}})
		}
		for _, m := range stampedValue.FindAllStringSubmatch(string(src), -1) {
			switch {
			case variables[m[1]]:
			case strings.HasPrefix(m[1], "$(") && strings.Contains(m[1], " "):
				recipes = append(recipes, recipe{file + ": " + m[1], []string{"sh", "-c", "echo " + m[1]}})
			default:
				t.Errorf("%s stamps %q without asking git", file, m[1])
			}
		}
		if len(recipes) == before {
			t.Errorf("%s: no tree-state recipe found", file)
		}
	}

	// A git hook's GIT_DIR or a person's git settings must not decide the result.
	env := []string{"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_SYSTEM=" + os.DevNull}
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") && !strings.HasPrefix(kv, "MAKE") {
			env = append(env, kv)
		}
	}
	none, clean, dirty := t.TempDir(), t.TempDir(), t.TempDir()
	for _, dir := range []string{clean, dirty} {
		cmd := exec.Command("git", "-C", dir, "init", "-q")
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git init: %v: %s", err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(dirty, "new.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, r := range recipes {
		for dir, want := range map[string]string{none: DefaultGitTreeState, clean: GitTreeStateClean, dirty: GitTreeStateDirty} {
			cmd := exec.Command(r.args[0], r.args[1:]...)
			cmd.Dir = dir
			// The ceiling stops git from finding a repository above the temporary directory.
			cmd.Env = append(env[:len(env):len(env)], "GIT_CEILING_DIRECTORIES="+filepath.Dir(dir))
			out, err := cmd.Output()
			if got := strings.TrimSpace(string(out)); err != nil || got != want {
				t.Errorf("%s\n got %q (%v), want %q", r.name, got, err, want)
			}
		}
	}
}
