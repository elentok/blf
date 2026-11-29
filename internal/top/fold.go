package top

// folds holds which items of one view are open. The zero V means closed. A
// search shows every item open and keeps what the person closed apart from the
// usual state, which clearing the search brings back.
type folds[K, V comparable] struct {
	searchOpen V       // what an open item is during a search
	kept       map[K]V // without a search; closed items are left out
	// closed overrides kept during a search.
	closed map[K]bool
}

func newFolds[K, V comparable](searchOpen V) folds[K, V] {
	return folds[K, V]{searchOpen: searchOpen, kept: map[K]V{}}
}

func (f folds[K, V]) get(key K, searching bool) V {
	switch {
	case !searching:
		return f.kept[key]
	case f.closed[key]:
		var closed V
		return closed
	}
	return f.searchOpen
}

func (f *folds[K, V]) set(key K, value V, searching bool) {
	var closed V
	switch {
	case searching:
		if f.closed == nil {
			f.closed = map[K]bool{}
		}
		f.closed[key] = value == closed
	case value == closed:
		delete(f.kept, key)
	default:
		f.kept[key] = value
	}
}

// openBoth opens an item for the search and for after it.
func (f *folds[K, V]) openBoth(key K, value V) {
	f.kept[key] = value
	delete(f.closed, key)
}

// resetSearch opens every item again for the next search.
func (f *folds[K, V]) resetSearch() { f.closed = nil }
