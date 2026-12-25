package launch

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/MayR-Labs/shipcase-go/internal/bundle"
)

// A packed program can make itself an app on the computer it runs on, with an
// icon, that opens without a terminal. What is made on a computer is trusted
// there, unlike a ready app that came through a browser.

// title is the name of the app for people
func title(b *bundle.Bundle) string { return cmp.Or(b.Title, b.Name) }

// installs tells whether running the program, without saying what to do, makes
// the app and opens it
func installs(b *bundle.Bundle, exe string, args []string) bool {
	return b.Install != nil && len(args) == 0 && !inApp(exe) && !isRoot() && hasScreen()
}

// makeAndOpen is what most people do with the program: they run it once
func makeAndOpen(b *bundle.Bundle, exe, home string) error {
	if b.Install == nil {
		return fmt.Errorf("%s was not packed to become an app. Run it without a command", b.Name)
	}
	if isRoot() {
		return errors.New("the app is for one person, so make it without sudo")
	}
	at, err := appPath(b)
	if err != nil {
		return err
	}
	if have, err := bundle.Open(programIn(b, at)); err == nil {
		same := have.ID() == b.ID()
		have.Close()
		if same {
			fmt.Printf("Opening %s\n", title(b))
			return openApp(b, at)
		}
	}
	if isOpen(home) {
		return fmt.Errorf("%s is open. Close it first, and then run this again to update it", title(b))
	}
	fmt.Printf("Making the app %s\n", title(b))
	if err := makeApp(b, exe, at); err != nil {
		return err
	}
	fmt.Printf("%s is in %s\nOpen it from there from now on. To take it away: %s app --remove\n", title(b), filepath.Dir(at), filepath.Base(exe))
	return openApp(b, at)
}

func removeApp(b *bundle.Bundle, home string) error {
	if b.Install == nil {
		return fmt.Errorf("%s was not packed to become an app", b.Name)
	}
	at, err := appPath(b)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(at); errors.Is(err, os.ErrNotExist) {
		fmt.Printf("There is no app %s here\n", title(b))
		return nil
	}
	if isOpen(home) {
		return fmt.Errorf("%s is open. Close it first", title(b))
	}
	if err := deleteApp(b, at); err != nil {
		return err
	}
	fmt.Printf("Removed %s. Its data is still in %s\n", title(b), home)
	return nil
}

// isOpen tells whether the app has its window open
func isOpen(home string) bool {
	f, err := os.OpenFile(filepath.Join(home, lockName), os.O_RDWR, 0)
	if err != nil {
		return false
	}
	defer f.Close()
	return lock(f, true, false) != nil
}
