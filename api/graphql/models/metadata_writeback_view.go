package models

type WriteBackTarget struct {
	Kind   string `json:"kind"`
	Action string `json:"action"`
	Reason string `json:"reason"`
}

type WriteBackIssue struct {
	Code    string `json:"code"`
	Field   string `json:"field"`
	Lang    string `json:"lang"`
	Message string `json:"message"`
}

type WriteBackDiff struct {
	Target   string `json:"target"`
	Field    string `json:"field"`
	Lang     string `json:"lang"`
	Current  string `json:"current"`
	Proposed string `json:"proposed"`
}

type WriteBackPlan struct {
	MediaID                   int               `json:"mediaId"`
	Revision                  int               `json:"revision"`
	Fingerprint               string            `json:"fingerprint"`
	CanExecute                bool              `json:"canExecute"`
	RequiresExternalOverwrite bool              `json:"requiresExternalOverwrite"`
	Targets                   []WriteBackTarget `json:"targets"`
	Blockers                  []WriteBackIssue  `json:"blockers"`
	Warnings                  []WriteBackIssue  `json:"warnings"`
	Diff                      []WriteBackDiff   `json:"diff"`
}

type WriteBackResult struct {
	LedgerID     string        `json:"ledgerId"`
	Status       string        `json:"status"`
	ManifestPath string        `json:"manifestPath"`
	Metadata     *MetadataView `json:"metadata"`
}
