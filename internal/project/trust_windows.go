package project

import "io/fs"

func trustOwnership(_ string, _ fs.FileInfo) error { return nil }
