package omni

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/siderolabs/omni/client/pkg/omnictl/config"
)

// interactive reports whether stdin and stderr are terminals; a variable so tests can override it.
var interactive = func() bool {
	return isTerminal(os.Stdin) && isTerminal(os.Stderr)
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()

	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// initConfig loads omniconfig. When the file is missing and the session is interactive,
// it asks for the Omni host and identity, writes the file, and loads it again.
// The browser login happens on the first API call, as with an existing config.
func initConfig(opts ClientOptions) (*config.Config, error) {
	conf, err := config.Init(opts.Omniconfig, false)
	if err == nil {
		return conf, nil
	}

	var pe *fs.PathError
	if interactive() && errors.Is(err, fs.ErrNotExist) && errors.As(err, &pe) {
		if perr := promptConfig(os.Stdin, os.Stderr, pe.Path); perr == nil {
			if conf, err = config.Init(opts.Omniconfig, false); err == nil {
				return conf, nil
			}
		} else if !errors.Is(perr, io.EOF) {
			return nil, fmt.Errorf("create omniconfig: %w", perr)
		}
	}

	return nil, loadError(err)
}

// promptConfig asks for the Omni FQDN and identity and writes a new omniconfig at path.
func promptConfig(in io.Reader, out io.Writer, path string) error {
	r := bufio.NewReader(in)
	ask := func(q string) (string, error) {
		_, _ = fmt.Fprint(out, q)
		line, err := r.ReadString('\n')
		line = strings.TrimSpace(line)
		if line == "" && err != nil {
			return "", err
		}

		return line, nil
	}

	_, _ = fmt.Fprintf(out, "No omniconfig found at %s. Let's create one.\n", path)

	host, err := ask("Omni host (e.g. omni.example.com): ")
	if err != nil {
		return err
	}

	host = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(host, "https://"), "http://"), "/")
	if host == "" || strings.ContainsAny(host, " \t/") {
		return fmt.Errorf("invalid host %q", host)
	}

	identity, err := ask("Your Omni identity (email): ")
	if err != nil {
		return err
	}

	if identity == "" || strings.ContainsAny(identity, " \t") {
		return fmt.Errorf("invalid identity %q", identity)
	}

	content := fmt.Sprintf("context: default\ncontexts:\n  default:\n    url: %s\n    auth:\n      siderov1:\n        identity: %s\n",
		strconv.Quote("https://"+host), strconv.Quote(identity))

	if err = os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}

	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}

	if _, err = f.WriteString(content); err != nil {
		_ = f.Close()

		return err
	}

	_, _ = fmt.Fprintf(out, "Wrote %s. A browser window will open to log in.\n", path)

	return f.Close()
}
