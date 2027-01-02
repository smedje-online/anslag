package review

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"strings"

	"github.com/smedje-online/anslag/internal/gitrepo"
	"github.com/smedje-online/anslag/internal/localstore"
)

const (
	registryName   = "series.json"
	registrySchema = 1
	pendingPrefix  = ".pending-"
)

type series struct {
	Name        string    `json:"series"`
	BaselineRef string    `json:"baseline_ref"`
	Baseline    string    `json:"baseline"`
	Revision    int       `json:"latest_revision"`
	Latest      Reference `json:"latest"`
}

type registry struct {
	Schema int               `json:"schema_version"`
	Series map[string]series `json:"series"`
}

type checkedRegistry struct {
	Data     registry `json:"registry"`
	Checksum string   `json:"sha256"`
}

var errNoAuthority = errors.New("review series authority is missing; restore the authoritative series.json or explicitly transition the existing series")

func readRegistry(reviews *os.Root) (checkedRegistry, error) {
	body, err := localstore.Read(reviews, registryName, metadataLimit)
	if errors.Is(err, fs.ErrNotExist) {
		return checkedRegistry{}, nil
	}
	if err != nil {
		return checkedRegistry{}, fmt.Errorf("could not read review series registry: %w", err)
	}
	var checked checkedRegistry
	if localstore.DecodeOwned(body, &checked) != nil {
		return checkedRegistry{}, errors.New("invalid or ambiguous review series registry")
	}
	canonical, err := json.Marshal(checked.Data)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(canonical)) != checked.Checksum ||
		checked.Data.Schema != registrySchema || checked.Data.Series == nil {
		return checkedRegistry{}, errors.New("review series registry checksum or metadata is invalid")
	}
	for key, item := range checked.Data.Series {
		if !ValidSeries(item.Name) || strings.ToLower(item.Name) != key ||
			!validRefText(item.BaselineRef) || !gitrepo.ValidObjectID(item.Baseline) ||
			item.Revision < 0 || item.Revision == math.MaxInt || !item.Latest.valid() || idSeries(item.Latest.ID) != key {
			return checkedRegistry{}, errors.New("invalid review series entry in the registry")
		}
	}
	return checked, nil
}

// Check names only when considering a new series. Existing directory names
// can disprove a fresh series, but can never establish the baseline or order.
// With no registry, even pending named material precludes initialisation.
func checkNewSeries(reviews *os.Root, key string, registryMissing bool) error {
	dir, err := reviews.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	for {
		names, readErr := dir.Readdirnames(256)
		for _, name := range names {
			name = strings.ToLower(name)
			if registryMissing {
				name = strings.TrimPrefix(name, pendingPrefix)
			}
			if reviewID.MatchString(name) && idSeries(name) != "" && (registryMissing || idSeries(name) == key) ||
				strings.HasPrefix(name, "series-") && (registryMissing || name == "series-"+key) ||
				strings.HasPrefix(name, revisionsPrefix) && (registryMissing || name == revisionsPrefix+key) {
				return errNoAuthority
			}
		}
		if errors.Is(readErr, io.EOF) {
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}

func (s series) matches(m Manifest, ref Reference) bool {
	return m.Series == s.Name && m.Baseline == s.Baseline && m.BaselineRef == s.BaselineRef &&
		m.Revision != nil && *m.Revision == s.Revision && s.Latest == ref
}

// Once the registry references staged material, preserve it for a retry
// even if creating the reservation or finalising the directory fails.
func replaceRegistry(reviews *os.Root, data registry) error {
	canonical, err := json.Marshal(data)
	if err != nil {
		return err
	}
	body, err := jsonBody(checkedRegistry{data, fmt.Sprintf("%x", sha256.Sum256(canonical))})
	if err != nil {
		return err
	}
	temp := ".pending-registry-" + strings.ToLower(rand.Text())
	defer reviews.Remove(temp)
	if err := localstore.Write(reviews, temp, body); err != nil {
		return err
	}
	return reviews.Rename(temp, registryName)
}

// Finish an interrupted publication from its exact registered pending
// material. Never recover a missing reservation for a finalised delivery.
func settleLatest(reviews *os.Root, current series) error {
	if err := checkNextRevision(reviews, current); err != nil {
		return err
	}
	dir, m, pending, err := openRegistered(reviews, current)
	if err != nil {
		return err
	}
	defer dir.Close()
	reservationErr := checkRevision(reviews, current)
	if reservationErr != nil && (!errors.Is(reservationErr, fs.ErrNotExist) || !pending) {
		return fmt.Errorf("could not confirm the reservation for %s R%d: %w", current.Name, current.Revision, reservationErr)
	}
	if !pending {
		return nil
	}
	if err := localstore.Sync(reviews); err != nil {
		return err
	}
	if reservationErr != nil {
		for _, expected := range m.Artifacts {
			got, err := describeFile(dir, expected.Path)
			if err != nil || got != expected {
				return fmt.Errorf("could not confirm staged review artifact %q", expected.Path)
			}
		}
		if m.Previous != nil {
			previous := current
			previous.Revision--
			previous.Latest = *m.Previous
			if err := checkRevision(reviews, previous); err != nil {
				return fmt.Errorf("could not confirm the preceding reservation: %w", err)
			}
		}
		if err := reserveRevision(reviews, current); err != nil {
			return err
		}
	} else if err := syncReservation(reviews, current); err != nil {
		return err
	}
	if err := dir.Close(); err != nil {
		return err
	}
	if err := reviews.Rename(pendingPrefix+current.Latest.ID, current.Latest.ID); err != nil {
		return err
	}
	return localstore.Sync(reviews)
}

func openRegistered(reviews *os.Root, current series) (*os.Root, Manifest, bool, error) {
	id := current.Latest.ID
	dir, err := localstore.OpenDir(reviews, id, false)
	pending := false
	if errors.Is(err, fs.ErrNotExist) {
		dir, err = localstore.OpenDir(reviews, pendingPrefix+id, false)
		pending = err == nil
		if errors.Is(err, fs.ErrNotExist) {
			// A writer can finish the rename between the two opens.
			dir, err = localstore.OpenDir(reviews, id, false)
		}
	}
	if err != nil {
		return nil, Manifest{}, false, fmt.Errorf("registered latest review %q could not be opened: %w", id, err)
	}
	m, ref, err := readManifest(dir, id)
	if err != nil || !current.matches(m, ref) {
		dir.Close()
		return nil, Manifest{}, false, fmt.Errorf("latest review %q disagrees with its published series registry", id)
	}
	return dir, m, pending, nil
}

func resolveDelivery(reviews *os.Root, reference string) (*os.Root, Manifest, bool, error) {
	if reviewID.MatchString(reference) {
		dir, m, _, err := openDelivery(reviews, reference)
		key := idSeries(reference)
		if key == "" || !errors.Is(err, fs.ErrNotExist) {
			return dir, m, false, err
		}
		// Finalised exact IDs never depend on series authority. Only an
		// unfinished rename needs the registry to prove publication.
		registered, readErr := readRegistry(reviews)
		if readErr == nil {
			if current, ok := registered.Data.Series[key]; ok && current.Latest.ID == reference {
				if err := checkRevision(reviews, current); err != nil {
					return nil, Manifest{}, false, fmt.Errorf("could not confirm the reservation for %s R%d: %w", current.Name, current.Revision, err)
				}
				return openRegistered(reviews, current)
			}
		}
		return nil, Manifest{}, false, err
	}
	registered, err := readRegistry(reviews)
	if err != nil {
		return nil, Manifest{}, false, err
	}
	if registered.Checksum == "" {
		return nil, Manifest{}, false, errNoAuthority
	}
	current, ok := registered.Data.Series[strings.ToLower(reference)]
	if !ok {
		return nil, Manifest{}, false, fmt.Errorf("review series %q was not found in the registry", reference)
	}
	if err := checkNextRevision(reviews, current); err != nil {
		return nil, Manifest{}, false, err
	}
	if err := checkRevision(reviews, current); err != nil {
		return nil, Manifest{}, false, fmt.Errorf("could not confirm the reservation for %s R%d: %w", current.Name, current.Revision, err)
	}
	return openRegistered(reviews, current)
}
