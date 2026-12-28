package main

// REC-07 (SR on #1882): the correction keys pinned outside the database. A stub in this commit.

import "github.com/Noemai-org/noema/services/core/record/verify"

func pinnedCorrectionKeys(env func(string) string, readFile func(string) ([]byte, error)) ([]verify.PinnedKey, error) {
	return nil, nil
}
