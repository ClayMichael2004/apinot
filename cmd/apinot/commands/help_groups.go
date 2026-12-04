package commands

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

type flagGroup struct {
	Title string
	Names []string
}

func applyGroupedFlagHelp(cmd *cobra.Command, groups []flagGroup) {
	cmd.SetUsageFunc(func(c *cobra.Command) error {
		out := c.OutOrStderr()
		fmt.Fprintf(out, "Usage:\n  %s\n", c.UseLine())
		if c.Example != "" {
			fmt.Fprintf(out, "\nExamples:\n%s\n", c.Example)
		}

		localFlags := c.LocalFlags()
		byName := make(map[string]*pflag.Flag)
		var ordered []*pflag.Flag
		localFlags.VisitAll(func(f *pflag.Flag) {
			if !f.Hidden {
				byName[f.Name] = f
				ordered = append(ordered, f)
			}
		})

		used := make(map[string]bool, len(byName))
		for _, g := range groups {
			fs := pflag.NewFlagSet(g.Title, pflag.ContinueOnError)
			count := 0
			for _, name := range g.Names {
				if f, ok := byName[name]; ok && !used[name] {
					fs.AddFlag(f)
					used[name] = true
					count++
				}
			}
			if count > 0 {
				usages := strings.TrimRight(fs.FlagUsages(), "\n")
				fmt.Fprintf(out, "\n%s:\n%s\n", g.Title, usages)
			}
		}

		remFS := pflag.NewFlagSet("Other Flags", pflag.ContinueOnError)
		remCount := 0
		for _, f := range ordered {
			if !used[f.Name] {
				remFS.AddFlag(f)
				remCount++
			}
		}
		if remCount > 0 {
			usages := strings.TrimRight(remFS.FlagUsages(), "\n")
			fmt.Fprintf(out, "\nOther Flags:\n%s\n", usages)
		}

		if c.HasAvailableInheritedFlags() {
			usages := strings.TrimRight(c.InheritedFlags().FlagUsages(), "\n")
			fmt.Fprintf(out, "\nGlobal Flags:\n%s\n", usages)
		}
		return nil
	})
}
