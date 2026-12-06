package ui

// ShowDetailMsg represents a request to switch to detail view
type ShowDetailMsg struct {
	file File
}

// newShowDetailMsg creates a message to switch to detail view
func newShowDetailMsg(file File) ShowDetailMsg {
	return ShowDetailMsg{file: file}
}

// FileListLoadedMsg carries the whole file list, once every trash is read
type FileListLoadedMsg struct {
	files []File
}

// deleteFinishedMsg says which files a permanent delete removed from the
// trash, of the tried, and which it could not delete
type deleteFinishedMsg struct {
	deleted []File
	tried   int
	failed  []deleteFailure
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
