// Package spacing defines Kairo's layout scale in logical pixels. These values
// apply to the UI, never to capture coordinates or exported image padding.
package spacing

const (
	Inline  = 4           // An icon and its label, or a title and its description.
	Related = 2 * Inline  // Controls in one group.
	Group   = 3 * Inline  // Adjacent groups in a compact panel.
	Panel   = 4 * Inline  // Window edges and parallel panes.
	Section = 6 * Inline  // Independent settings sections.
	PageEnd = 8 * Inline  // Trailing space in a scrolling page.
	Empty   = 12 * Inline // Inset around an empty state.
)
