package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/MayR-Labs/shipcase-go/internal/config"
	"github.com/MayR-Labs/shipcase-go/internal/project"
	"github.com/MayR-Labs/shipcase-go/internal/target"
	"github.com/spf13/cobra"
)

func initCommand() *cobra.Command {
	var yes, force bool
	c := &cobra.Command{
		Use: "init [folder]", Short: "Make " + config.File + ", where the project keeps its options", Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, err := folder(args)
			if err != nil {
				return err
			}
			p := &packer{dir: dir, Config: config.New(), init: true, log: cmd.ErrOrStderr()}
			if !yes && canAsk() {
				p.ask = askTerminal
			}
			return p.writeConfig(force)
		},
	}
	c.Flags().BoolVarP(&yes, "yes", "y", false, "ask nothing, and use the usual choices")
	c.Flags().BoolVar(&force, "force", false, "replace the file if there is one")
	return c
}

// writeConfig makes the project's file. The version is not in it, because it
// would win over the one in package.json for ever after.
func (p *packer) writeConfig(replace bool) error {
	file := filepath.Join(p.dir, config.File)
	if _, err := os.Lstat(file); err == nil && !replace {
		return fmt.Errorf("%s is already there. Add --force to replace it", file)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	app, err := project.Detect(p.dir, p.Framework)
	if err != nil {
		return err
	}
	p.about(app)
	targets, err := p.choose()
	if err != nil {
		return err
	}
	p.Name = app.Name
	if err := p.save(p.Config, targets, replace); err != nil {
		return err
	}
	p.say("Made %s, and %s for the help that editors give.\nFill in what the app needs, then run shipcase build.", file, config.SchemaFile)
	return nil
}

// save writes the project's file, and the schema that it points at
func (p *packer) save(c *config.Config, targets []target.Target, replace bool) error {
	c.Targets = nil
	for _, t := range targets {
		c.Targets = append(c.Targets, t.String())
	}
	c.Schema = "./" + config.SchemaFile
	schema := filepath.Join(p.dir, filepath.FromSlash(config.SchemaFile))
	if err := os.MkdirAll(filepath.Dir(schema), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(schema, config.Schema, 0o644); err != nil {
		return err
	}
	return config.Write(p.dir, c, replace)
}
