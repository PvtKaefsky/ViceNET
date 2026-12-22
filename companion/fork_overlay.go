package main

var ovHideLast string

// ovHideReason names the first reason that hides ViceNet's own window, or "" when the window is visible: the game's
// window isn't found, it isn't in front, or the game is paused.
func ovHideReason(visible, found, front bool) string {
	switch {
	case visible:
		return ""
	case !found:
		return "no game window"
	case !front:
		return "not in front"
	}
	return "paused"
}

// ovNoteHide logs the reason that hides ViceNet's own window when it differs from the one before. "" stands for none.
// Only the overlay's thread calls it.
func ovNoteHide(why string) {
	if why == ovHideLast {
		return
	}
	ovHideLast = why
	if why == "" {
		logf("overlay: nothing hides ViceNet's own window now")
		return
	}
	logf("overlay: ViceNet's own window is hidden: %s", why)
}
