package main

// paneKind distinguishes a leaf from a split.
type paneKind string

const (
	paneKindPane  paneKind = "pane"
	paneKindSplit paneKind = "split"
)

// paneTree represents either a terminal leaf or a pair separated by a divider.
type paneTree struct {
	Kind  paneKind  `json:"kind"`
	ID    string    `json:"id,omitempty"`
	Dir   paneAxis  `json:"dir,omitempty"`
	Ratio float64   `json:"ratio,omitempty"`
	A     *paneTree `json:"a,omitempty"`
	B     *paneTree `json:"b,omitempty"`
}

// paneAxis describes a divider's layout.
type paneAxis string

const (
	paneAxisRow    paneAxis = "row"
	paneAxisColumn paneAxis = "column"
)

// terminalTab tracks a terminal strip entry and its focused leaf.
type terminalTab struct {
	id      string
	tree    *paneTree
	focused string
	name    string
	zoomed  bool
}

// pane creates a leaf.
func pane(id string) *paneTree {
	// not ported
	return nil
}

// newChoiceID allocates a transient launcher choice.
func newChoiceID() string {
	// not ported
	return ""
}

// isChoice identifies a transient choice.
func isChoice(id string) bool {
	// not ported
	return false
}

// panesOf lists leaves in reading order.
func panesOf(tree *paneTree) []string {
	// not ported
	return nil
}

// terminalsOf lists live panes without choices.
func terminalsOf(tree *paneTree) []string {
	// not ported
	return nil
}

// namingPane selects the pane supplying the tab label.
func namingPane(tab terminalTab, fromOf func(string) string) string {
	// not ported
	return ""
}

// replacePane substitutes a started terminal for a choice.
func replacePane(tree *paneTree, id, by string) *paneTree {
	// not ported
	return nil
}

// splitPane splits the target in two.
func splitPane(tree *paneTree, target, added string, dir paneAxis) *paneTree {
	// not ported
	return nil
}

// removePane removes a leaf and promotes its sibling.
func removePane(tree *paneTree, id string) *paneTree {
	// not ported
	return nil
}

// movePane moves a pane beside another.
func movePane(tree *paneTree, id, target, side string) *paneTree {
	// not ported
	return nil
}

// sideAt finds the nearest edge.
func sideAt(x, y float64) string {
	// not ported
	return ""
}

// moveBefore moves a tab before another or to the end.
func moveBefore(tabs []terminalTab, id, before string) []terminalTab {
	// not ported
	return nil
}

// setRatio resizes the divider at path.
func setRatio(tree *paneTree, path []int, ratio float64) *paneTree {
	// not ported
	return nil
}

// equalize shares space equally between panes.
func equalize(tree *paneTree) *paneTree {
	// not ported
	return nil
}

// neighbour finds the adjacent pane with the longest shared edge.
func neighbour(tree *paneTree, id, dir string) string {
	// not ported
	return ""
}

// stepPane cycles through leaves.
func stepPane(tree *paneTree, id string, step int) string {
	// not ported
	return ""
}

// nudge moves the nearest relevant divider.
func nudge(tree *paneTree, id, dir string, amount float64) *paneTree {
	// not ported
	return nil
}

// parseTree restores a stored tree retaining only known terminals.
func parseTree(raw []byte, known []string) *paneTree {
	// not ported
	return nil
}
