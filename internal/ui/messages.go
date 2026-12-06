package ui

// ShowDetailMsg represents a request to switch to detail view
type ShowDetailMsg struct {
	file File
}

// newShowDetailMsg creates a message to switch to detail view
func newShowDetailMsg(file File) ShowDetailMsg {
	return ShowDetailMsg{file: file}
}

// FileListLoadedMsg carries the file list, loaded at start or reloaded
// after files are deleted
type FileListLoadedMsg struct {
	files []File
	// deleted are the files deleted before the list was reloaded
	deleted []File
	// tried is how many files the delete was asked for
	tried int
	// failed are the files that could not be deleted, and why
	failed []deleteFailure
}

// deleteFailure is a file that could not be deleted, and why
type deleteFailure struct {
	file File
	err  error
}

// errorMsg represents any error that occurred during UI operations
type errorMsg struct {
	err error
}

func (e errorMsg) Error() string { return e.err.Error() }
