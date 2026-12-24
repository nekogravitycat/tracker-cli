package kit

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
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
	answer, _ := Interruptible(func() (string, error) {
		return bufio.NewReader(in).ReadString('\n')
	})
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
		data, err := readHidden(int(os.Stdin.Fd()))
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

// Interruptible runs a read from the terminal and gives up on Ctrl-C. Such a
// read cannot be cancelled, so a command that catches the signal would wait on.
// The abandoned read ends when the process exits.
func Interruptible[T any](read func() (T, error)) (T, error) {
	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, os.Interrupt)
	defer signal.Stop(interrupted)

	type result struct {
		value T
		err   error
	}
	done := make(chan result, 1)
	go func() {
		value, err := read()
		done <- result{value, err}
	}()
	select {
	case r := <-done:
		return r.value, r.err
	case <-interrupted:
		var none T
		return none, errors.New("interrupted")
	}
}

// readHidden reads a line from the terminal fd without echoing it. It restores
// the terminal itself, as an interrupted read leaves echo off.
func readHidden(fd int) ([]byte, error) {
	state, err := term.GetState(fd)
	if err != nil {
		return nil, err
	}
	data, err := Interruptible(func() ([]byte, error) { return term.ReadPassword(fd) })
	if err != nil {
		return nil, errors.Join(err, term.Restore(fd, state))
	}
	return data, nil
}
