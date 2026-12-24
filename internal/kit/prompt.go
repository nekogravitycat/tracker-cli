package kit

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

// Interactive reports whether a person can see a prompt and answer it.
func Interactive() bool {
	return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stderr.Fd()))
}

// Ask prints question and reports whether the answer was yes.
func Ask(in io.Reader, w io.Writer, question string) bool {
	fmt.Fprint(w, question+" [y/N] ")
	// A read error leaves the answer empty or partial, and only an explicit
	// yes is accepted.
	answer, _ := bufio.NewReader(in).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return true
	}
	return false
}

// ReadToken takes an API token from in (fromStdin) or from a hidden prompt.
func ReadToken(in io.Reader, w io.Writer, prompt string, fromStdin, interactive bool) (string, error) {
	var token string
	switch {
	case fromStdin:
		line, err := bufio.NewReader(in).ReadString('\n')
		if err != nil && line == "" {
			return "", errors.New("empty token")
		}
		token = strings.TrimPrefix(line, "\ufeff")
	case interactive:
		fmt.Fprint(w, prompt)
		data, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(w)
		if err != nil {
			return "", err
		}
		token = string(data)
	default:
		return "", errors.New("no terminal to type the token into: use --token-stdin")
	}
	if token = strings.TrimSpace(token); token == "" {
		return "", errors.New("empty token")
	}
	return token, nil
}
