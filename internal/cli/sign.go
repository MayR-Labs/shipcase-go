package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/MayR-Labs/shipcase-go/internal/target"
)

// Signing with an Apple Developer ID is optional. It lets Macs open what came
// through a browser. Apple's own tools do it, so it needs a Mac.

// checkSigning finds out what is missing before a long build
func (p *packer) checkSigning(ctx context.Context, targets []target.Target) error {
	if p.Mac.SignIdentity == "" {
		if p.Mac.NotaryProfile != "" {
			return errors.New("mac.notaryProfile needs mac.signIdentity too, because Apple only checks signed apps")
		}
		return nil
	}
	if !slices.ContainsFunc(targets, func(t target.Target) bool { return t.OS == "darwin" }) {
		return nil
	}
	if runtime.GOOS != "darwin" {
		return errors.New("signing for Macs needs a Mac. Build there, or leave mac.signIdentity out")
	}
	if p.Mac.NotaryProfile != "" {
		if out, err := exec.CommandContext(ctx, "xcrun", "--find", "notarytool").CombinedOutput(); err != nil {
			return fmt.Errorf("notarytool was not found. Install Xcode or its command line tools: %s", out)
		}
	}
	return nil
}

// signMac signs a program, or the folder of an app. The program unpacks the app
// and starts it as a process of its own, so it needs no exceptions itself.
func (p *packer) signMac(ctx context.Context, at string) error {
	args := []string{"--force", "--options", "runtime", "--sign", p.Mac.SignIdentity}
	if p.Mac.SignIdentity != "-" { // which is no identity, to try this without one
		args = append(args, "--timestamp")
	}
	if p.mac != nil {
		args = append(args, "--identifier", p.mac.ID)
	}
	return tool(ctx, "signing failed", "codesign", append(args, at)...)
}

// notarize has Apple check a zip, and waits for the answer
func (p *packer) notarize(ctx context.Context, zip string) error {
	p.say("Apple is checking the app. This can take some minutes")
	return tool(ctx, "Apple did not accept the app", "xcrun", "notarytool", "submit", zip, "--keychain-profile", p.Mac.NotaryProfile, "--wait")
}

// finishMac signs what was packed for a Mac, if the project wants that. program
// is the file by itself, and zipped tells whether it goes in a .app.
func (p *packer) finishMac(ctx context.Context, program string, zipped bool) (string, error) {
	if p.Mac.SignIdentity == "" {
		if !zipped {
			return program, nil
		}
		return program + ".zip", p.zipMac(program+".zip", program)
	}
	dir, err := os.MkdirTemp("", "shipcase-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	out := program + ".zip"
	pack := func(from string) error {
		return tool(ctx, "the zip could not be made", "ditto", "-c", "-k", "--keepParent", from, out)
	}
	if !zipped {
		if err := p.signMac(ctx, program); err != nil || p.Mac.NotaryProfile == "" {
			return program, err
		}
		// Apple takes no loose programs, and there is no place in one for the
		// answer, so Macs ask Apple about it when it is opened
		defer os.Remove(out)
		if err := pack(program); err != nil {
			return "", err
		}
		return program, p.notarize(ctx, out)
	}
	if err := p.zipMac(out, program); err != nil {
		return "", err
	}
	if err := tool(ctx, "the app could not be unpacked", "ditto", "-x", "-k", out, dir); err != nil {
		return "", err
	}
	app := filepath.Join(dir, p.mac.Title+".app")
	if err := p.signMac(ctx, app); err != nil {
		return "", err
	}
	if err := pack(app); err != nil || p.Mac.NotaryProfile == "" {
		return out, err
	}
	if err := p.notarize(ctx, out); err != nil {
		return "", err
	}
	if err := tool(ctx, "the answer of Apple could not be added", "xcrun", "stapler", "staple", app); err != nil {
		return "", err
	}
	return out, pack(app)
}

func tool(ctx context.Context, wrong, name string, args ...string) error {
	if out, err := exec.CommandContext(ctx, name, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w\n%s", wrong, err, out)
	}
	return nil
}
