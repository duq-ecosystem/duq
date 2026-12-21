// Package screen is the terminal of the installer, the ports Screen, Pairing and SignIn of install: on a terminal the
// styled screen, without one the plain screen, which prints lines.
package screen

import (
	"context"
	"os"

	"golang.org/x/term"

	"github.com/duq-ecosystem/duq/internal/install"
)

// The texts of the check of a sign-in's answer: the same for every engine.
const (
	checking = "Checking the answer"
	signedIn = "Signed in"
)

// notEmpty refuses an empty answer: a sign-in has nothing to do with one.
func notEmpty(_ context.Context, answer string) (string, error) {
	if answer == "" {
		return "The answer is empty.", nil
	}
	return "", nil
}

// Terminal reports whether in and out are both terminals, which the styled screen draws on.
func Terminal(in, out *os.File) bool {
	return term.IsTerminal(int(in.Fd())) && term.IsTerminal(int(out.Fd()))
}

// For returns the styled screen on in and out, which runs with the environment environ, when terminal says they are
// terminals, and the plain one otherwise; errOut receives the standard error of the plain screen's steps.
func For(terminal bool, in, out, errOut *os.File, environ []string) install.Screen {
	if terminal {
		return NewStyled(in, out, environ)
	}
	return NewPlain(in, out, errOut)
}

// ForPairing returns the pairing of For.
func ForPairing(terminal bool, in, out *os.File, environ []string) install.Pairing {
	if terminal {
		return NewStyled(in, out, environ)
	}
	return NewPlain(in, out, nil)
}

// ForSignIn returns the sign-in of For.
func ForSignIn(terminal bool, in, out *os.File, environ []string) install.SignIn {
	if terminal {
		return styledSignIn{NewStyled(in, out, environ)}
	}
	return plainSignIn{NewPlain(in, out, nil)}
}
