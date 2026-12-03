package gui

// mainWindowName names the window opened from the command line.
const mainWindowName = "main"

// closeRequestedEvent names the event that tells a window's frontend its
// close button was used. Events reach every window, so the name carries
// the window's name and each window listens only for its own.
func closeRequestedEvent(window string) string {
	return "mergediff:close-requested:" + window
}

// conflictsChangedEvent names the event that tells a Conflicts window
// (window parent) to refresh: one of its merge windows opened or closed.
func conflictsChangedEvent(parent string) string {
	return "mergediff:conflicts-changed:" + parent
}

// entrySavedEvent names the event that tells a directory window (window
// parent) one of its entries was saved from a diff window: it calls
// DirRecheck to refresh the rows.
func entrySavedEvent(parent string) string {
	return "mergediff:entry-saved:" + parent
}

// childSwitchedEvent names the event that tells a list window (window
// parent) one of its file windows switched to another of its files (the
// event's data): the list selects that file's row.
func childSwitchedEvent(parent string) string {
	return "mergediff:child-switched:" + parent
}

// Error codes the frontend gets with a failed bound call, in the rejected
// promise's error.cause.code (see marshalError).
const (
	codeNotSaveable   = "notSaveable"
	codeChangedOnDisk = "changedOnDisk"
)
