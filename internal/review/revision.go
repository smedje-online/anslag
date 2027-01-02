package review

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/smedje-online/anslag/internal/localstore"
)

const revisionsPrefix = "revisions-"

func revisionDir(current series) string {
	return revisionsPrefix + strings.ToLower(current.Name)
}

func revisionName(revision int) string {
	return fmt.Sprintf("R%d.json", revision)
}

func checkNextRevision(reviews *os.Root, current series) error {
	dir, err := localstore.OpenDir(reviews, revisionDir(current), false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer dir.Close()
	_, err = dir.Lstat(revisionName(current.Revision + 1))
	if err == nil {
		return fmt.Errorf("review series registry is behind an existing reservation for %s R%d", current.Name, current.Revision+1)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func checkRevision(reviews *os.Root, current series) error {
	dir, err := localstore.OpenDir(reviews, revisionDir(current), false)
	if err != nil {
		return err
	}
	defer dir.Close()
	body, err := localstore.Read(dir, revisionName(current.Revision), metadataLimit)
	if err != nil {
		return err
	}
	var reserved series
	if localstore.DecodeOwned(body, &reserved) != nil || reserved != current {
		return fmt.Errorf("review series registry disagrees with the immutable reservation for %s R%d", current.Name, current.Revision)
	}
	return nil
}

// Commit a fully staged, registered revision without ever replacing a slot.
// The temporary file is synced before the atomic, no-replace link.
func reserveRevision(reviews *os.Root, current series) error {
	dir, err := localstore.OpenDir(reviews, revisionDir(current), true)
	if err != nil {
		return err
	}
	defer dir.Close()
	body, err := jsonBody(current)
	if err != nil {
		return err
	}
	temp := ".pending-" + strings.ToLower(rand.Text())
	defer dir.Remove(temp)
	if err := localstore.Write(dir, temp, body); err != nil {
		return err
	}
	if err := dir.Link(temp, revisionName(current.Revision)); err != nil {
		return fmt.Errorf("could not reserve %s R%d without replacing an existing reference: %w", current.Name, current.Revision, err)
	}
	if err := localstore.Sync(dir); err != nil {
		return err
	}
	return localstore.Sync(reviews)
}

// A reservation might be visible after a failed sync. Before finalising a
// pending delivery, ensure its registry and reservation are both durable.
func syncReservation(reviews *os.Root, current series) error {
	dir, err := localstore.OpenDir(reviews, revisionDir(current), false)
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := localstore.Sync(dir); err != nil {
		return err
	}
	return localstore.Sync(reviews)
}
