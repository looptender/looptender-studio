package studio

import "slices"

const (
	noMemoryStore     = "No memory store is named."
	noSuchMemoryStore = "No such memory store."
	noSharedRules     = "No shared rules file."
	noSuchRecord      = "No such record."
	noSuchLane        = "No such lane."
	noReportYet       = "This lane has no report.md yet."
)

func answers(err error, texts ...string) bool {
	return err != nil && slices.Contains(texts, err.Error())
}

func storeGone(err error) bool {
	return answers(err, noMemoryStore, noSuchMemoryStore)
}
