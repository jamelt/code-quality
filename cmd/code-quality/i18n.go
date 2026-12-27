package main

import (
	"io"

	"github.com/spf13/cobra"

	"codequality/i18n"
)

const i18nHelp = `Checks the message catalogues against a message-ID convention.
For the English catalogue (i18n.catalog in the config, a flat "id: text" map
shared by the web app and the Go server), a short phrase's ID is the phrase
itself in lowercase snake_case, and no two IDs may have the same text.

Like go and web it ratchets and prices its findings on the same debt scale;
--diff REF judges only the IDs the branch adds, so older debt never blocks,
while a full report lists every entry, legacy debt included. --llm does
nothing here.`

func newI18NCommand(f *flags, out io.Writer) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "i18n [flags]",
		Short: "Check the message catalogues",
		Long:  i18nHelp,
		RunE: func(_ *cobra.Command, _ []string) error {
			failed, err := runI18N(*f, out)
			if err == nil && failed {
				return errFailed
			}
			return err
		},
	}
	return cmd
}

// runI18N checks the message catalogues, writes the reports and says whether
// the run failed.
func runI18N(f flags, out io.Writer) (bool, error) {
	inv, err := setup(f)
	if err != nil {
		return false, err
	}
	res, err := i18n.Run(inv.cfg, i18n.Options{Root: inv.root, DiffRef: f.diff, Baseline: f.baseline})
	if err != nil {
		return false, err
	}
	return inv.finish(res, out)
}
