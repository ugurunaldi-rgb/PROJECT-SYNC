package connections

// Trashes reports whether deleting in a connection of this kind puts the file
// in the service's recycle bin. Only there does FlingSync delete or move for a
// person.
func Trashes(kind string) bool {
	switch kind {
	case GDriveOAuth, OneDriveOAuth, OneDriveApp, DropboxOAuth, BoxOAuth:
		return true
	}
	return false
}
