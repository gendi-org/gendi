package cmd

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/gendi-org/gendi/internal/unifieddiff"
	"github.com/gendi-org/gendi/yaml"
)

// FormatConfig holds the flags of the fmt subcommand. With no flag set, the
// subcommand prints the formatted config.
type FormatConfig struct {
	List  bool
	Write bool
	Diff  bool
}

func (c *FormatConfig) RegisterFlags(flags *flag.FlagSet) {
	flags.BoolVar(&c.List, "l", false, "List the files that fmt changes")
	flags.BoolVar(&c.Write, "w", false, "Write the result to the file instead of the standard output")
	flags.BoolVar(&c.Diff, "d", false, "Print a diff instead of the formatted config")
}

// apply formats one config. name is the path of the config, or the name of
// the standard input.
func (c *FormatConfig) apply(name string, src []byte, stdout io.Writer) error {
	out, err := yaml.Format(name, src)
	if err != nil {
		return err
	}
	if !c.List && !c.Write && !c.Diff {
		_, err := stdout.Write(out)
		return err
	}
	if bytes.Equal(src, out) {
		return nil
	}
	if c.List {
		if _, err := fmt.Fprintln(stdout, name); err != nil {
			return err
		}
	}
	if c.Write {
		// The file exists, so WriteFile keeps its mode. WriteFile also
		// follows a symlink and does not replace it.
		if err := os.WriteFile(name, out, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
	}
	if c.Diff {
		return unifieddiff.Diff{Context: 3}.Write(stdout, name, src, out)
	}
	return nil
}
