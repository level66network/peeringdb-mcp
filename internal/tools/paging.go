package tools

import "fmt"

type listPage struct {
	page
	NextOffset int    `json:"next_offset,omitempty" jsonschema:"offset that lists the following entries, left out after the last one"`
	Note       string `json:"note,omitempty"`
}

// paginate lists up to limit items from offset on, and says in a note how to get
// those that follow. hint is added to that note.
func paginate[T any](items []T, offset, limit int, hint string) ([]T, listPage) {
	start := min(offset, len(items))
	listed, shown := cut(items[start:], limit)
	shown.Total = len(items)
	out := listPage{page: shown}
	switch {
	case shown.Truncated:
		out.NextOffset = start + len(listed)
		out.Note = fmt.Sprintf("%d more: call again with offset %d%s",
			shown.Total-out.NextOffset, out.NextOffset, hint)
	case len(listed) == 0 && shown.Total > 0:
		out.Note = fmt.Sprintf("offset %d is past the last of %d entries", offset, shown.Total)
	}
	return listed, out
}
