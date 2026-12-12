package syncer

import (
	"os"
	"strings"

	"doom-bridge/internal/fetch"
	"doom-bridge/internal/runner"
)

// iwadIndex finds a local IWAD by SHA-256, hashing DoomRunnerPlus's IWADs once per sync.
type iwadIndex struct {
	files  []runner.IWAD
	hashed bool
	bySum  map[string]string
}

func newIwadIndex(doc *runner.Doc) *iwadIndex { return &iwadIndex{files: doc.IWADs()} }

func (x *iwadIndex) find(trusted []string) (string, error) {
	if !x.hashed {
		x.bySum = map[string]string{}
		for _, f := range x.files {
			if st, err := os.Stat(f.Path); err != nil || st.IsDir() {
				continue
			}
			sum, err := fetch.HashFile(f.Path)
			if err != nil {
				continue
			}
			if _, dup := x.bySum[sum]; !dup {
				x.bySum[sum] = f.Path
			}
		}
		x.hashed = true
	}
	for _, t := range trusted {
		if p, ok := x.bySum[strings.ToLower(t)]; ok {
			return p, nil
		}
	}
	return "", nil
}
