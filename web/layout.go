package web

import (
	"fmt"
	"sort"
	"strings"

	"codequality/config"
	"codequality/model"
)

// layoutFindings flags <script setup> blocks whose sections are out of the
// configured order (none when no order is configured).
func layoutFindings(sc scope, order []string, r *config.Rule) []model.Finding {
	if len(order) == 0 {
		return nil
	}
	var out []model.Finding
	for _, f := range sc.files {
		lf, ok := sc.facts[f.Abs]
		if !ok || lf.Layout == nil || !f.checkedBy(r) {
			continue
		}
		if bad, first := outOfOrder(lf.Layout, order); bad > 0 {
			msg := fmt.Sprintf("%d sections out of order, first %s; expected %s",
				bad, first.Section, strings.Join(order, " > "))
			out = append(out, f.finding(model.Finding{Rule: model.RuleViewLayout, Line: first.Line, Value: bad, Message: msg}))
		}
	}
	return out
}

// outOfOrder counts sections that come after a section the order puts
// later, and returns the first of them. Sections the order does not name
// are ignored.
func outOfOrder(seq []section, order []string) (int, section) {
	rank := map[string]int{}
	for i, s := range order {
		rank[s] = i + 1
	}
	bad, latest := 0, 0
	var first section
	for _, s := range seq {
		r := rank[s.Section]
		if r == 0 {
			continue
		}
		if r < latest {
			if bad == 0 {
				first = s
			}
			bad++
			continue
		}
		latest = r
	}
	return bad, first
}

// layoutNotes describe the layouts in use, so a team can pick one: the
// consensus order (sections by their average position) and how many
// components already follow it, then the most common exact orders.
func layoutNotes(facts map[string]lintFile) []string {
	var seqs [][]section
	for _, lf := range facts {
		if len(lf.Layout) > 0 {
			seqs = append(seqs, lf.Layout)
		}
	}
	if len(seqs) == 0 {
		return nil
	}
	consensus := consensusOrder(seqs)
	follow := 0
	for _, s := range seqs {
		if bad, _ := outOfOrder(s, consensus); bad == 0 {
			follow++
		}
	}
	notes := []string{fmt.Sprintf("view layout: consensus order %s; %d of %d <script setup> components follow it",
		strings.Join(consensus, " > "), follow, len(seqs))}
	return append(notes, commonOrders(seqs, 3)...)
}

// consensusOrder sorts sections by their average relative position.
func consensusOrder(seqs [][]section) []string {
	sum, count := map[string]float64{}, map[string]int{}
	for _, seq := range seqs {
		seen := map[string]bool{}
		for i, s := range seq {
			if seen[s.Section] {
				continue
			}
			seen[s.Section] = true
			sum[s.Section] += float64(i) / float64(max(1, len(seq)-1))
			count[s.Section]++
		}
	}
	names := make([]string, 0, len(sum))
	for n := range sum {
		names = append(names, n)
	}
	avg := func(n string) float64 { return sum[n] / float64(count[n]) }
	sort.Slice(names, func(i, j int) bool { return avg(names[i]) < avg(names[j]) })
	return names
}

func commonOrders(seqs [][]section, n int) []string {
	counts := map[string]int{}
	for _, seq := range seqs {
		names := make([]string, len(seq))
		for i, s := range seq {
			names[i] = s.Section
		}
		counts[strings.Join(names, " > ")]++
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if counts[keys[i]] != counts[keys[j]] {
			return counts[keys[i]] > counts[keys[j]]
		}
		return keys[i] < keys[j]
	})
	var out []string
	for _, k := range keys[:min(n, len(keys))] {
		out = append(out, fmt.Sprintf("view layout: %d components use %s", counts[k], k))
	}
	return out
}
