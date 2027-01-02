// Package review prepares and validates local review deliveries.
package review

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/smedje-online/anslag/internal/fingerprint"
	"github.com/smedje-online/anslag/internal/gitrepo"
	"github.com/smedje-online/anslag/internal/localstore"
	"github.com/smedje-online/anslag/internal/project"
	"github.com/smedje-online/anslag/internal/verification"
)

type Problem struct {
	Code int
	Err  error
}

func (p *Problem) Error() string { return p.Err.Error() }
func (p *Problem) Unwrap() error { return p.Err }

func problem(code int, format string, args ...any) error {
	return &Problem{code, fmt.Errorf(format, args...)}
}

type Request struct {
	Base, Series string
	Assignments  []string
	// Verify is called only after preflight. The CLI handles authority;
	// ordinary preparation has no callback and cannot execute checks.
	Verify func() (string, error)
}

func open(root string, create bool) (*os.Root, error) {
	storage, err := localstore.OpenAnslag(root, create)
	if err != nil {
		return nil, err
	}
	defer storage.Close()
	return localstore.OpenDir(storage, "reviews", create)
}

func Prepare(ctx context.Context, version, root string, request Request) (Delivery, error) {
	if !validRefText(request.Base) || !utf8.ValidString(root) {
		return Delivery{}, problem(2, "Review baseline and repository paths must be valid UTF-8.")
	}
	assignments, err := describeAssignments(root, request.Assignments)
	if err != nil {
		return Delivery{}, problem(2, "Could not read review assignments: %v.", err)
	}
	reviews, err := open(root, true)
	if err != nil {
		return Delivery{}, problem(1, "Could not open review storage safely: %v.", err)
	}
	defer reviews.Close()
	lock, err := localstore.Lock(reviews, ".publish.lock", true)
	if err != nil {
		return Delivery{}, problem(1, "Could not lock review publication: %v.", err)
	}
	defer lock.Close()
	var current series
	var existing bool
	var authority checkedRegistry
	key := strings.ToLower(request.Series)
	if request.Series != "" {
		authority, err = readRegistry(reviews)
		if err != nil {
			return Delivery{}, problem(1, "Could not establish review series authority: %v.", err)
		}
		current, existing = authority.Data.Series[key]
		if !existing {
			if err := checkNewSeries(reviews, key, authority.Checksum == ""); err != nil {
				return Delivery{}, problem(1, "Could not initialise review series %q: %v.", request.Series, err)
			}
		}
	}
	base, baseRef := current.Baseline, request.Base
	if existing {
		baseRef = current.BaselineRef
		if request.Base != baseRef && request.Base != base {
			resolved, err := gitrepo.ResolveBaseline(request.Base)
			if err != nil || resolved != base {
				return Delivery{}, problem(2, "Review series %q is pinned to %s. Use %q or the pinned commit.", current.Name, base, baseRef)
			}
		}
		if _, err := gitrepo.ResolveBaseline(base); err != nil {
			return Delivery{}, problem(1, "The pinned baseline commit %s is unavailable.", base)
		}
	} else {
		base, err = gitrepo.ResolveBaseline(request.Base)
		if err != nil {
			return Delivery{}, err
		}
		current = series{Name: request.Series, Baseline: base, BaselineRef: baseRef}
	}
	id := "review-"
	if current.Name != "" {
		id += strings.ToLower(current.Name) + "--"
	}
	id += strings.ToLower(rand.Text())
	m := Manifest{Schema: schema, Summary: Summary{ID: id, Series: current.Name, Repository: filepath.Base(root), Baseline: base},
		Root: root, BaselineRef: baseRef, TreeAlgorithm: gitrepo.TreeAlgorithm, Assignments: assignments}
	if current.Name != "" {
		rev := 0
		if existing {
			rev = current.Revision + 1
			previous := current.Latest
			m.Previous = &previous
			if err := settleLatest(reviews, current); err != nil {
				return Delivery{}, problem(1, "Could not confirm the registered latest review: %v.", err)
			}
		}
		m.Revision = &rev
	}
	run := ""
	if request.Verify != nil {
		run, err = request.Verify()
		if err != nil {
			return Delivery{}, err
		}
		if err := confirmPublicationRoot(root, reviews, lock, key, authority.Checksum, existing); err != nil {
			return Delivery{}, err
		}
	}
	if err := ctx.Err(); err != nil && run == "" {
		return Delivery{}, problem(1, "Review preparation was cancelled.")
	}
	var prior *os.Root
	var previous Manifest
	if m.Previous != nil {
		prior, previous, err = openPredecessor(reviews, m)
		if err != nil {
			return Delivery{}, problem(1, "Could not confirm the preceding review: %v.", err)
		}
		defer prior.Close()
	}
	pending := pendingPrefix + id
	if current.Name != "" && authority.Checksum == "" {
		// Record a confirmed empty installation before staging named
		// material. If interrupted before commit, the empty registry
		// proves any pending IDs are unpublished.
		authority.Data = registry{registrySchema, make(map[string]series)}
		if err := replaceRegistry(reviews, authority.Data); err != nil {
			return Delivery{}, problem(3, "Could not initialise review series registry: %v.", err)
		}
		if err := localstore.Sync(reviews); err != nil {
			return Delivery{}, problem(3, "Could not sync review series registry: %v.", err)
		}
	}
	if err := reviews.Mkdir(pending, 0700); err != nil {
		return Delivery{}, problem(3, "Could not stage review material: %v.", err)
	}
	committed := false
	defer func() {
		if !committed {
			reviews.RemoveAll(pending)
		}
	}()
	dir, err := localstore.OpenDir(reviews, pending, false)
	if err != nil {
		return Delivery{}, problem(3, "Could not open staged review material: %v.", err)
	}
	defer dir.Close()

	var changes Changes
	var patches []FileRef
	err = gitrepo.WithReviewTrees(base, func(trees *gitrepo.ReviewTrees) error {
		if trees.Status.Root != root {
			return problem(1, "The inspected repository root changed during review preparation.")
		}
		m.Head, m.WorkingTree, m.CandidateTree = *trees.Status.Head, trees.Status.Identity, trees.Candidate
		files, stats, patch, err := stagePatch(dir, completeDiff, base, trees)
		if err != nil {
			return err
		}
		changes.Complete, m.Complete = files, stats
		patches = append(patches, patch)
		if prior != nil {
			priorTree, err := replayPatch(trees, prior, previous.Artifacts[2], base, previous.CandidateTree)
			if err != nil {
				return err
			}
			files, stats, patch, err := stagePatch(dir, incrementDiff, priorTree, trees)
			if err != nil {
				return err
			}
			changes.Incremental, m.Incremental = &files, &stats
			patches = append(patches, patch)
		}
		m.Verification = verification.ReviewObservation(version, trees.Status, run, nil)
		if m.Verification.Invalid() {
			return problem(1, "Verification evidence integrity is compromised.")
		}
		return nil
	})
	if err != nil {
		// Preserve diagnostics about observed evidence in the CLI without
		// presenting an unpublished review ID as a delivery.
		return Delivery{Manifest: m, Changes: changes}, err
	}
	status, err := gitrepo.InspectTreeIdentity()
	if err != nil {
		return Delivery{}, err
	}
	if err := compareCandidate(status, m); err != nil {
		return Delivery{}, err
	}
	if err := checkAssignments(root, assignments); err != nil {
		return Delivery{}, problem(1, "Could not confirm review assignment integrity: %v.", err)
	}
	m.CreatedAt = time.Now().UTC()
	ref, err := stageManifest(dir, &m, changes, patches)
	if err != nil {
		return Delivery{}, problem(3, "Could not finalise review material: %v.", err)
	}
	if err := dir.Close(); err != nil {
		return Delivery{}, problem(3, "Could not close staged review material: %v.", err)
	}
	if _, err := reviews.Lstat(id); !errors.Is(err, fs.ErrNotExist) {
		return Delivery{}, problem(3, "Could not reserve a unique review ID.")
	}
	if current.Name != "" {
		// Stage and sync before recording the intent in the registry.
		// The immutable slot then commits that exact revision. A retry
		// can finish it without allocating the same revision again.
		if err := localstore.Sync(reviews); err != nil {
			return Delivery{}, problem(3, "Could not sync staged review material: %v.", err)
		}
		current.Revision, current.Latest = *m.Revision, ref
		authority.Data.Series[key] = current
		if err := replaceRegistry(reviews, authority.Data); err != nil {
			return Delivery{}, problem(3, "Could not publish the review series registry: %v.", err)
		}
		committed = true
		if err := localstore.Sync(reviews); err != nil {
			return Delivery{}, problem(3, "Could not sync review series publication for %s: %v.", id, err)
		}
		if err := reserveRevision(reviews, current); err != nil {
			return Delivery{}, problem(3, "Could not commit review series publication for %s: %v.", id, err)
		}
	}
	if err := reviews.Rename(pending, id); err != nil {
		return Delivery{}, problem(3, "Could not finalise review directory %s: %v.", id, err)
	}
	if err := localstore.Sync(reviews); err != nil {
		return Delivery{}, problem(3, "Could not sync review publication: %v.", err)
	}
	return Delivery{Manifest: m, Changes: changes}, nil
}

func confirmPublicationRoot(root string, reviews *os.Root, lock *os.File, key, checksum string, existing bool) error {
	fresh, err := open(root, false)
	if err != nil {
		return problem(1, "Review storage changed during verification.")
	}
	defer fresh.Close()
	opened, oldErr := reviews.Stat(".")
	now, newErr := fresh.Stat(".")
	if oldErr != nil || newErr != nil || !os.SameFile(opened, now) {
		return problem(1, "Review storage changed during verification.")
	}
	held, heldErr := lock.Stat()
	onDisk, diskErr := fresh.Lstat(".publish.lock")
	if heldErr != nil || diskErr != nil || !os.SameFile(held, onDisk) {
		return problem(1, "Review publication lock changed during verification.")
	}
	if key != "" {
		registry, err := readRegistry(fresh)
		if err != nil || registry.Checksum != checksum {
			return problem(1, "Review series authority changed during verification.")
		}
		if !existing {
			if err := checkNewSeries(fresh, key, checksum == ""); err != nil {
				return problem(1, "Could not confirm review series authority after verification: %v.", err)
			}
		} else {
			current := registry.Data.Series[key]
			if err := checkNextRevision(fresh, current); err != nil {
				return problem(1, "Could not confirm review series authority after verification: %v.", err)
			}
			if err := checkRevision(fresh, current); err != nil {
				return problem(1, "Could not confirm the latest reservation after verification: %v.", err)
			}
		}
	}
	return nil
}

func stagePatch(dir *os.Root, name, base string, trees *gitrepo.ReviewTrees) ([]gitrepo.DiffFile, gitrepo.DiffStats, FileRef, error) {
	file, err := dir.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return nil, gitrepo.DiffStats{}, FileRef{}, problem(3, "Could not stage the review patch: %v.", err)
	}
	diffErr := trees.Diff(base, file)
	if err := errors.Join(diffErr, file.Sync(), file.Close()); err != nil {
		return nil, gitrepo.DiffStats{}, FileRef{}, err
	}
	ref, err := describeFile(dir, name)
	if err != nil {
		return nil, gitrepo.DiffStats{}, FileRef{}, err
	}
	reconstructed, err := replayPatch(trees, dir, ref, base, trees.Candidate)
	if err != nil {
		return nil, gitrepo.DiffStats{}, FileRef{}, err
	}
	files, stats, err := trees.Inventory(base, reconstructed)
	return files, stats, ref, err
}

func replayPatch(trees *gitrepo.ReviewTrees, dir *os.Root, ref FileRef, base, expected string) (string, error) {
	info, err := dir.Lstat(ref.Path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != ref.Size {
		return "", problem(1, "Review patch %q is missing or damaged.", ref.Path)
	}
	file, err := fingerprint.OpenRegular(dir, ref.Path, info)
	if err != nil {
		return "", problem(1, "Could not safely open review patch %q.", ref.Path)
	}
	defer file.Close()
	sum := sha256.New()
	reader := io.TeeReader(file, sum)
	tree, err := trees.Replay(base, reader, ref.Size != 0)
	if err != nil {
		return "", problem(1, "Could not replay review patch %q: %v", ref.Path, err)
	}
	if n, err := file.Seek(0, io.SeekCurrent); err != nil || n != ref.Size ||
		fmt.Sprintf("%x", sum.Sum(nil)) != ref.Checksum || tree != expected {
		return "", problem(1, "Review patch %q does not reproduce its recorded tree or checksum.", ref.Path)
	}
	return tree, nil
}

func stageManifest(dir *os.Root, m *Manifest, changes Changes, patches []FileRef) (Reference, error) {
	body, err := jsonBody(changes)
	if err != nil {
		return Reference{}, err
	}
	if err := localstore.Write(dir, changesFile, body); err != nil {
		return Reference{}, err
	}
	if err := localstore.Write(dir, summaryFile, []byte(markdownSummary(m.Summary))); err != nil {
		return Reference{}, err
	}
	for _, path := range []string{summaryFile, changesFile} {
		ref, err := describeFile(dir, path)
		if err != nil {
			return Reference{}, err
		}
		m.Artifacts = append(m.Artifacts, ref)
	}
	m.Artifacts = append(m.Artifacts, patches...)
	if !m.valid(m.ID) {
		return Reference{}, errors.New("review manifest is internally inconsistent")
	}
	body, err = jsonBody(m)
	if err != nil {
		return Reference{}, err
	}
	ref := Reference{m.ID, fmt.Sprintf("%x", sha256.Sum256(body))}
	err = errors.Join(localstore.Write(dir, "manifest.json", body),
		localstore.Write(dir, "manifest.sha256", []byte(ref.Checksum+"\n")), localstore.Sync(dir))
	return ref, err
}

func openDelivery(reviews *os.Root, id string) (*os.Root, Manifest, Reference, error) {
	dir, err := localstore.OpenDir(reviews, id, false)
	if err != nil {
		return nil, Manifest{}, Reference{}, fmt.Errorf("could not open review %q: %w", id, err)
	}
	m, ref, err := readManifest(dir, id)
	if err != nil {
		dir.Close()
		// This is an existing directory, so a missing manifest is not
		// equivalent to a missing delivery directory.
		return nil, Manifest{}, Reference{}, fmt.Errorf("could not validate review %q: %v", id, err)
	}
	return dir, m, ref, nil
}

func openPredecessor(reviews *os.Root, m Manifest) (*os.Root, Manifest, error) {
	dir, previous, ref, err := openDelivery(reviews, m.Previous.ID)
	if err != nil {
		return nil, Manifest{}, err
	}
	if *m.Previous != ref || previous.Root != m.Root || previous.Series != m.Series || previous.Baseline != m.Baseline ||
		previous.BaselineRef != m.BaselineRef || previous.Revision == nil || *previous.Revision != *m.Revision-1 {
		dir.Close()
		return nil, Manifest{}, fmt.Errorf("review %q does not match the recorded preceding delivery", previous.ID)
	}
	return dir, previous, nil
}

func Read(version, root, reference string, validate, verbose bool) (Delivery, error) {
	reviews, err := open(root, false)
	if err != nil {
		return Delivery{}, problem(1, "Could not open review storage: %v.", err)
	}
	defer reviews.Close()
	dir, m, pending, err := resolveDelivery(reviews, reference)
	if err != nil {
		return Delivery{}, problem(1, "%v.", err)
	}
	defer dir.Close()
	data := Delivery{Manifest: m, pending: pending}
	summary, summaryErr := readMaterialFile(dir, m.Artifacts[0])
	if summaryErr == nil && string(summary) != markdownSummary(m.Summary) {
		summaryErr = errors.New("recorded review summary does not match the manifest")
	}
	if !validate {
		if summaryErr != nil {
			return Delivery{}, problem(1, "%v.", summaryErr)
		}
		data.Historical = string(summary)
		if verbose {
			data.Changes, err = readChanges(dir, m)
			if err != nil {
				return Delivery{}, problem(1, "%v.", err)
			}
			if err := gitrepo.WithReviewHistory(m.Baseline, func(trees *gitrepo.ReviewTrees) error {
				return checkInventory(trees, reviews, dir, m, data.Changes)
			}); err != nil {
				return Delivery{}, problem(1, "Could not verify the recorded review inventory: %v.", err)
			}
		}
		return data, nil
	}
	recorded, inventoryErr := readChanges(dir, m)
	data.Changes = recorded
	failure := errors.Join(summaryErr, inventoryErr, checkAssignments(root, m.Assignments))
	err = gitrepo.WithReviewTrees(m.Baseline, func(trees *gitrepo.ReviewTrees) error {
		candidateErr := compareCandidate(trees.Status, m)
		if candidateErr == nil && trees.Candidate != m.CandidateTree {
			candidateErr = errors.New("current candidate Git tree differs from the recorded candidate")
		}
		patchErr := checkInventory(trees, reviews, dir, m, recorded)
		observed := verification.ReviewObservation(version, trees.Status, "", &m.Verification)
		data.Observation = &observed
		var evidenceErr error
		if observed.Invalid() {
			evidenceErr = errors.New("referenced verification evidence integrity is compromised")
		}
		return errors.Join(candidateErr, patchErr, evidenceErr)
	})
	if err := errors.Join(failure, err); err != nil {
		return data, problem(1, "Review validation failed: %v.", err)
	}
	return data, nil
}

func checkInventory(trees *gitrepo.ReviewTrees, reviews, dir *os.Root, m Manifest, recorded Changes) error {
	return errors.Join(
		checkPatch(trees, dir, m.Artifacts[2], m.Baseline, m, recorded.Complete),
		checkIncrement(trees, reviews, dir, m, recorded.Incremental),
	)
}

func checkIncrement(trees *gitrepo.ReviewTrees, reviews, dir *os.Root, m Manifest, files *[]gitrepo.DiffFile) error {
	if m.Previous == nil {
		return nil
	}
	prior, previous, err := openPredecessor(reviews, m)
	if err != nil {
		return err
	}
	defer prior.Close()
	priorTree, err := replayPatch(trees, prior, previous.Artifacts[2], m.Baseline, previous.CandidateTree)
	if err != nil {
		return err
	}
	var recorded []gitrepo.DiffFile
	if files != nil {
		recorded = *files
	}
	return checkPatch(trees, dir, m.Artifacts[3], priorTree, m, recorded)
}

func checkPatch(trees *gitrepo.ReviewTrees, dir *os.Root, ref FileRef, base string, m Manifest, recorded []gitrepo.DiffFile) error {
	target, err := replayPatch(trees, dir, ref, base, m.CandidateTree)
	if err != nil || recorded == nil {
		return err // A missing/unreadable inventory was reported separately.
	}
	files, _, err := trees.Inventory(base, target)
	if err != nil {
		return err
	}
	if m.Schema == legacySchema {
		for i := range files {
			files[i].Classification = ""
		}
	}
	if !slices.Equal(files, recorded) {
		return fmt.Errorf("%s inventory does not match reconstructed Git changes for %s", changesFile, ref.Path)
	}
	return nil
}

func compareCandidate(status gitrepo.Status, m Manifest) error {
	root, err := project.CanonicalRoot(status.Root)
	if err != nil || root != m.Root {
		return errors.New("current repository identity differs from the recorded repository")
	}
	if status.IdentityError != nil {
		return fmt.Errorf("current candidate identity is unavailable: %w", status.IdentityError)
	}
	if status.Head == nil || *status.Head != m.Head || status.Identity != m.WorkingTree {
		return errors.New("current candidate differs from the recorded revision or working-tree fingerprint")
	}
	return nil
}
