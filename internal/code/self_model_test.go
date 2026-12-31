package code

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/autarchy-ai/starchart/internal/finding"
)

// TestSelfModelFileChanges checks that the repository model finds each kind of
// file change in production code, and permits reads and changes by tests.
func TestSelfModelFileChanges(t *testing.T) {
	m := selfModel(t)
	dir := inspectFixture(t, map[string]string{
		"go.mod": "module " + m.Module + "\n\ngo 1.27.0\n",
		"internal/code/read.go": `package code

import "os"

func read(r *os.Root) { _, _ = r.ReadFile("a"); _, _ = os.ReadFile("a") }
`,
		"internal/code/write.go": `package code

import (
	_ "io/ioutil"
	"os"
	_ "syscall"
)

func write(r *os.Root, f *os.File) {
	_ = r.WriteFile("a", nil, 0)
	_ = f.Truncate(0)
	_ = os.WriteFile("a", nil, 0)
	_ = os.NewFile(3, "a")
}
`,
		"internal/code/write_test.go": `package code

import "os"

func writeInTest(r *os.Root) { _ = r.WriteFile("a", nil, 0); _ = os.WriteFile("a", nil, 0) }
`,
	})
	graph, err := Load(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	active, err := CheckActive(t.Context(), dir, m)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range finding.Sort(slices.Concat(Check(m, selfModelPath, graph), active.Findings)) {
		// The fixture omits the other components, so ignore findings about the model.
		if f.Location != selfModelPath {
			got = append(got, f.Location+" "+f.Rule)
		}
	}
	var want []string
	for line := range strings.FieldsSeq("4 6 10 11 12 13") {
		want = append(want, "internal/code/write.go:"+line+" no-file-changes")
	}
	slices.Sort(got)
	slices.Sort(want)
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("findings (-want +got):\n%s", diff)
	}
}
