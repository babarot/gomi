package trash

import "sync/atomic"

// Progress counts the items of a listing: how many there are, as far as
// the listing has found, and how many of them are read. Storages count
// into it while they list, from several goroutines; a UI reads it to show
// how far the listing has got. A nil Progress counts nothing.
//
// A Progress made with NewProgress is also handed the files of each trash
// as soon as that trash is listed, before the listing returns, so that a
// UI can show them while the other trashes are read.
type Progress struct {
	total   atomic.Int64
	read    atomic.Int64
	onBatch func([]*File)
}

// NewProgress is a Progress that hands onBatch the files of each trash as
// it is listed. onBatch is called from the storages' goroutines, at the
// same time for different storages, and must not keep them waiting; the
// files it is handed are those the listing returns, not changed after.
func NewProgress(onBatch func([]*File)) *Progress {
	return &Progress{onBatch: onBatch}
}

// Batch hands the files of a trash just listed to the Progress's onBatch
func (p *Progress) Batch(files []*File) {
	if p != nil && p.onBatch != nil && len(files) > 0 {
		p.onBatch(files)
	}
}

// AddTotal adds n items found to list
func (p *Progress) AddTotal(n int) {
	if p != nil {
		p.total.Add(int64(n))
	}
}

// AddRead adds n items read
func (p *Progress) AddRead(n int) {
	if p != nil {
		p.read.Add(int64(n))
	}
}

// Counts returns how many items are read and how many there are so far
func (p *Progress) Counts() (read, total int) {
	if p == nil {
		return 0, 0
	}
	return int(p.read.Load()), int(p.total.Load())
}

// progressLister is a Storage that counts its listing into a Progress
type progressLister interface {
	ListWithProgress(p *Progress) ([]*File, error)
}

// batcher is a Storage that hands each of its trashes to Progress.Batch
// as it lists it; the Manager hands the whole list of another storage
type batcher interface {
	BatchesEachTrash()
}
