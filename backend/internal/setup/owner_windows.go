package setup

import "os"

// giveToDirOwner does nothing: the assistant only runs as another user in its
// Linux container.
func giveToDirOwner(*os.File) error { return nil }
