package config

import (
	"github.com/pkg/errors"
)

// I18N configures `codequality i18n`: the message catalogues and their rules.
type I18N struct {
	// Catalog is the message catalogue to check, a flat "id: text" YAML map,
	// relative to the root; empty turns the i18n check off.
	Catalog string    `yaml:"catalog"`
	Rules   I18NRules `yaml:"rules"`
}

// I18NRules holds one block per message-catalogue rule.
type I18NRules struct {
	MsgID Rule `yaml:"msgid"`
}

func defaultI18N() I18N {
	return I18N{
		Rules: I18NRules{
			// A new ID never repeats a text the catalogue already has, and
			// a short phrase's ID is the phrase in lowercase snake_case.
			MsgID: Rule{Enabled: true, PhraseWords: 4, Minutes: 5},
		},
	}
}

// I18N

func (c *I18N) compile() error {
	for name, r := range c.Rules.byName() {
		if err := r.compile(); err != nil {
			return errors.Wrapf(err, "rules.%s", name)
		}
	}
	return nil
}

// I18NRules

// Gates reports whether findings of the named rule can fail a run.
func (rs *I18NRules) Gates(name string) bool {
	r := rs.Get(name)
	return r != nil && !r.ReportOnly
}

// Get returns the settings of the named rule, or nil for an unknown name.
func (rs *I18NRules) Get(name string) *Rule {
	return rs.byName()[name]
}

func (rs *I18NRules) byName() map[string]*Rule {
	return map[string]*Rule{"msgid": &rs.MsgID}
}
