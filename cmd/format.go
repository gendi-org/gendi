package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
)

// Format formats the config files at paths in the canonical layout. With no
// paths, it formats the config on stdin. It stops at the first file that
// fails.
func Format(cfg FormatConfig, paths []string, stdin io.Reader, stdout io.Writer) error {
	if len(paths) == 0 {
		if cfg.Write {
			return errors.New("cannot use -w with the standard input")
		}
		src, err := io.ReadAll(stdin)
		if err != nil {
			return fmt.Errorf("read the standard input: %w", err)
		}
		return cfg.apply("<standard input>", src, stdout)
	}

	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if info.IsDir() {
			return fmt.Errorf("%s is a directory: give the config files", path)
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := cfg.apply(path, src, stdout); err != nil {
			return err
		}
	}
	return nil
}
