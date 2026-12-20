package store

// TagNames returns the vocabulary from sidecars and inline tags without
// loading the notes or their display metadata on each completion request.
func (s *Store) TagNames() ([]string, error) {
	rows, err := s.runner().Query("SELECT DISTINCT tag FROM tags ORDER BY tag")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

// NotesWithTag selects exact occurrences. A parent tag and its descendants
// are separate symbols even when a search would return the whole subtree.
func (s *Store) NotesWithTag(name string) ([]NoteRef, error) {
	rows, err := s.runner().Query(
		`SELECT n.id, n.kind, n.title, n.flags
		 FROM tags t JOIN notes n ON n.id = t.note_id
		 WHERE t.tag = ? ORDER BY n.mtime DESC, n.id`, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanNoteRefs(rows)
}
