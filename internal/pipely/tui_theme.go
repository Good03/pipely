package pipely

import "github.com/gdamore/tcell/v2"

// Palette shared by every TUI screen.
var (
	purple      = tcell.NewHexColor(0xb694ff)
	charcoal    = tcell.NewHexColor(0x171522)
	surface     = tcell.NewHexColor(0x30263e) // dialogs, tabs and other raised panels
	textPrimary = tcell.NewHexColor(0xeee8fa)
	textMuted   = tcell.NewHexColor(0xc9bedb)
)

// Style tags for tview dynamic colors.
const (
	accentTag = "[#b694ff::b]"
	resetTag  = "[-:-:-]"
	accentHex = "#b694ff"
)
