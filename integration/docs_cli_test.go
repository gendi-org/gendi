package integration

import (
	"flag"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/gendi-org/gendi/cmd"
	"github.com/gendi-org/gendi/xmaps"
)

const docsCLIPage = "../site/content/docs/cli.md"

// A table row: | `--name type` | description | notes |, or | `-n` | ... for
// the flags of fmt.
var flagRowRe = regexp.MustCompile("(?m)^\\| `(--?)([a-z-]+)[^`]*` \\| ([^|]*?) \\|")

// TestDocsCLI keeps the flag tables of the CLI page in step with the flags
// that the generator and its fmt subcommand register. The tables are the only
// place where the flags have documentation, and nothing else would notice a
// renamed or forgotten one.
//
// The description column must be the flag's usage string verbatim; anything
// the page wants to add goes in the third column.
func TestDocsCLI(t *testing.T) {
	page, err := os.ReadFile(docsCLIPage)
	if err != nil {
		t.Fatalf("read %s: %v", docsCLIPage, err)
	}

	tests := []struct {
		name string
		// section is the heading of the section that holds the table, ""
		// for the start of the page.
		section  string
		register func(*flag.FlagSet)
	}{
		{
			name:     "generator",
			register: (&cmd.Config{}).RegisterFlags,
		},
		{
			name:     "fmt",
			section:  "Format Configs",
			register: (&cmd.FormatConfig{}).RegisterFlags,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The text from the heading to the next heading of the same level.
			// The generator section has a second table further down, keyed by
			// pass name rather than flag.
			text := string(page)
			if tt.section != "" {
				_, after, ok := strings.Cut(text, "\n## "+tt.section+"\n")
				if !ok {
					t.Fatalf("%s has no section %q", docsCLIPage, tt.section)
				}
				text = after
			}
			table, _, _ := strings.Cut(text, "\n## ")

			documented := map[string]string{}
			rows := map[string]string{}
			for _, m := range flagRowRe.FindAllStringSubmatch(table, -1) {
				documented[m[2]] = strings.TrimSpace(m[3])
				rows[m[2]] = rowFor(table, m[1]+m[2])
			}

			fs := flag.NewFlagSet(tt.name, flag.ContinueOnError)
			tt.register(fs)

			registered := map[string]*flag.Flag{}
			fs.VisitAll(func(f *flag.Flag) { registered[f.Name] = f })

			for _, name := range xmaps.OrderedKeys(registered) {
				f := registered[name]
				desc, ok := documented[name]
				if !ok {
					t.Errorf("flag %s is registered but missing from %s", name, docsCLIPage)

					continue
				}

				if desc != f.Usage {
					t.Errorf("flag %s is described as %q, but its usage string is %q",
						name, desc, f.Usage)
				}

				// A meaningful default belongs in the row, so a reader does not
				// have to run the binary to find it. Booleans default to false
				// and say nothing.
				if f.DefValue != "" && f.DefValue != "false" &&
					!strings.Contains(rows[name], f.DefValue) {
					t.Errorf("flag %s defaults to %q, which its row does not mention",
						name, f.DefValue)
				}
			}

			for _, name := range xmaps.OrderedKeys(documented) {
				if _, ok := registered[name]; !ok {
					t.Errorf("%s documents %s, which the %s command does not register",
						docsCLIPage, name, tt.name)
				}
			}

			if len(registered) == 0 || len(documented) == 0 {
				t.Fatalf("nothing checked (%d registered, %d documented) — has the table "+
					"or RegisterFlags been restructured?", len(registered), len(documented))
			}
		})
	}
}

// rowFor returns the whole table row that documents a flag. name includes
// its dashes.
func rowFor(table, name string) string {
	for line := range strings.SplitSeq(table, "\n") {
		if strings.HasPrefix(line, "| `"+name) {
			return line
		}
	}

	return ""
}
