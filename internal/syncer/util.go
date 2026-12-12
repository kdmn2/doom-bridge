package syncer

import "os"

func removeDir(dir string) { _ = os.RemoveAll(dir) }
