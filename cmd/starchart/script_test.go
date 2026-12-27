package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"
	"github.com/rogpeppe/go-internal/txtar"
)

// TestMain lets the scripts run the starchart command from the test binary.
func TestMain(m *testing.M) {
	testscript.Main(m, map[string]func(){"starchart": main})
}

// TestScripts runs the command contract tests in testdata/script. Each
// script that needs a module writes its own files or uses the baseline
// command, so the packages loader runs the go command offline with the build
// cache of the test.
func TestScripts(t *testing.T) {
	cache := os.Getenv("GOCACHE")
	if cache == "" {
		dir, err := os.UserCacheDir()
		if err != nil {
			t.Fatalf("find the user cache directory: %v", err)
		}
		cache = filepath.Join(dir, "go-build")
	}
	testscript.Run(t, testscript.Params{
		Dir: "testdata/script",
		Cmds: map[string]func(*testscript.TestScript, bool, []string){
			"appendfile": appendFile,
			"baseline":   writeBaseline,
			"exitcode":   checkExitCode,
			"nullist":    writeNULList,
			"replace":    replaceText,
		},
		Setup: func(env *testscript.Env) error {
			env.Setenv("GOCACHE", cache)
			env.Setenv("GOPATH", filepath.Join(env.WorkDir, ".gopath"))
			env.Setenv("GOPROXY", "off")
			env.Setenv("GOTOOLCHAIN", "local")
			// Component reports give the version of the toolchain that runs the tests.
			env.Setenv("GOVERSION", runtime.Version())
			return nil
		},
	})
}

// writeBaseline writes the shared valid module to the current directory. It
// fails if a file exists, so a script cannot hide a change to the module.
func writeBaseline(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 0 {
		ts.Fatalf("usage: baseline")
	}
	archive, err := txtar.ParseFile(filepath.Join("testdata", "baseline.txtar"))
	ts.Check(err)
	ts.Check(txtar.Write(archive, ts.MkAbs(".")))
}

// replaceText replaces text that occurs exactly once in a file.
func replaceText(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 3 {
		ts.Fatalf("usage: replace file old new")
	}
	text := ts.ReadFile(args[0])
	if n := strings.Count(text, args[1]); n != 1 {
		ts.Fatalf("replace: %q occurs %d times in %s, want 1", args[1], n, args[0])
	}
	ts.Check(os.WriteFile(ts.MkAbs(args[0]), []byte(strings.Replace(text, args[1], args[2], 1)), 0o600))
}

// appendFile adds the text of the second file to the end of the first file.
func appendFile(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 2 {
		ts.Fatalf("usage: appendfile file more")
	}
	ts.Check(os.WriteFile(ts.MkAbs(args[0]), []byte(ts.ReadFile(args[0])+ts.ReadFile(args[1])), 0o600))
}

// writeNULList converts lines to the output format of git diff -z.
func writeNULList(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 2 {
		ts.Fatalf("usage: nullist lines file")
	}
	ts.Check(os.WriteFile(ts.MkAbs(args[1]), []byte(strings.ReplaceAll(ts.ReadFile(args[0]), "\n", "\x00")), 0o600))
}

// checkExitCode preserves the command output and checks its exact exit status.
func checkExitCode(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) < 2 {
		ts.Fatalf("usage: exitcode status command [args...]")
	}
	want, err := strconv.Atoi(args[0])
	if err != nil || want < 0 || want > 255 {
		ts.Fatalf("invalid exit status %q", args[0])
	}
	got := 0
	if err := ts.Exec(args[1], args[2:]...); err != nil {
		var status interface{ ExitCode() int }
		if !errors.As(err, &status) {
			ts.Fatalf("run command: %v", err)
		}
		got = status.ExitCode()
	}
	if got != want {
		ts.Fatalf("exit status: got %d, want %d", got, want)
	}
}
