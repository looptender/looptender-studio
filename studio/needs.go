package studio

func approvalNeed(n Need) bool {
	return n.Kind == "handoff_approval" || n.Kind == "local_claim_approval"
}

type needsYou struct {
	approvals map[string]int
	loops     map[string]Loop
}

func needsOf(snap Snapshot) needsYou {
	n := needsYou{approvals: map[string]int{}, loops: map[string]Loop{}}
	for _, l := range snap.Loops {
		n.loops[l.Key] = l
	}
	for _, need := range snap.NeedsYou {
		if approvalNeed(need) {
			n.approvals[need.Key]++
		}
	}
	return n
}

func (n needsYou) loop(l Loop) bool {
	return l.NeedsYou || n.approvals[l.Key] > 0
}

func (n needsYou) unlisted() int {
	count := 0
	for key, c := range n.approvals {
		if l, ok := n.loops[key]; !ok || l.Archived {
			count += c
		}
	}
	return count
}

func needsYouCount(snap Snapshot) int {
	n := needsOf(snap)
	count := n.unlisted()
	if snap.Work == nil {
		for _, l := range snap.Loops {
			if !l.Archived && n.loop(l) {
				count++
			}
		}
		return count
	}
	for _, it := range snap.Work.Items {
		l, ok := n.loops[it.Loop]
		if !ok {
			continue
		}
		if n.loop(l) {
			count++
		}
		for _, ln := range it.Lanes {
			if laneMatches("needs", l, ln) {
				count++
			}
		}
	}
	return count
}
