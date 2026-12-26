package transfer

import (
	"context"
	"slices"
	"strings"

	"github.com/anthonygrimes/paddock/internal/git"
	"github.com/anthonygrimes/paddock/internal/projectname"
)

// The kinds of refs in a record. Sent and accepted have one for each branch:
// <kind>/<branch>.
const (
	sent     = "sent"
	accepted = "accepted"
	// An imported ref's name ends in a commit instead of a branch: the last one
	// that the project in the VM had. The host does not have it, so the ref points
	// at an empty tree.
	imported = "imported"
)

// refPrefix starts the names of all refs about projects in an instance.
func refPrefix(instance string) string { return "refs/paddock/" + instance + "/" }

// RefPrefix starts the names of all refs about a project.
func RefPrefix(instance, project string) string {
	return refPrefix(instance) + refEncoder.Replace(project) + "/"
}

// Git does not allow a part of a ref to start with a dot, to end in ".lock" or to
// have two dots in a row, all of which a project's name may do. No name has a "%",
// so decoding always gives the name back.
var (
	refEncoder = strings.NewReplacer(".", "%2E")
	refDecoder = strings.NewReplacer("%2E", ".")
)

// Record is a repository's record of the project it was added as.
type Record struct {
	Project string
	// Sent is a commit that was sent, which the project in the VM should have.
	// It is "" if the project was only imported.
	Sent string
	// Imported is a commit that the project in the VM had when it was imported from
	// there, or "" if it was not, or was reset since.
	Imported string
	// Known are the commits that were sent or accepted. The host's repository has
	// all of them.
	Known []string
	refs  []recordRef
}

type recordRef struct {
	git.Ref
	kind   string // "sent", "accepted" or "imported"
	branch string
}

// ReadRecord returns repo's record for an instance. ok is false if it has none.
func ReadRecord(ctx context.Context, repo git.Repo, instance string) (rec Record, ok bool, err error) {
	prefix := refPrefix(instance)
	refs, err := repo.Refs(ctx, prefix)
	if err != nil {
		return Record{}, false, err
	}
	for _, ref := range refs {
		project, rest, _ := strings.Cut(strings.TrimPrefix(ref.Name, prefix), "/")
		project = refDecoder.Replace(project)
		// Add keeps a repository to one project per instance.
		if !projectname.Valid(project) || rec.Project != "" && project != rec.Project {
			continue
		}
		rec.Project = project
		kind, branch, _ := strings.Cut(rest, "/")
		rec.refs = append(rec.refs, recordRef{Ref: ref, kind: kind, branch: branch})
		if kind == sent && rec.Sent == "" {
			rec.Sent = ref.Object
		}
		if kind == imported && git.IsHash(branch) {
			rec.Imported = branch
		}
		if (kind == sent || kind == accepted) && !slices.Contains(rec.Known, ref.Object) {
			rec.Known = append(rec.Known, ref.Object)
		}
	}
	return rec, rec.Anchor() != "", nil
}

// Anchor returns a commit that the project in the VM should have, by which to
// recognize it.
func (r Record) Anchor() string {
	if r.Sent != "" {
		return r.Sent
	}
	return r.Imported
}

// RecordImported records in repo that its files were imported from a project whose
// last commit was head.
func RecordImported(ctx context.Context, repo git.Repo, instance, project, head string) error {
	tree, err := repo.EmptyTree(ctx)
	if err != nil {
		return err
	}
	return repo.UpdateRefs(ctx, []git.Ref{{Name: RefPrefix(instance, project) + imported + "/" + head, Object: tree}}, nil)
}

// Forget deletes the record.
func (r Record) Forget(ctx context.Context, repo git.Repo) error {
	var remove []string
	for _, ref := range r.refs {
		remove = append(remove, ref.Name)
	}
	return repo.UpdateRefs(ctx, nil, remove)
}

// SentAt returns the commit that was last sent of a branch, or "".
func (r Record) SentAt(branch string) string { return r.at(sent, branch) }

// AcceptedAt returns the commit that was last accepted of a branch, or "".
func (r Record) AcceptedAt(branch string) string { return r.at(accepted, branch) }

func (r Record) at(kind, branch string) string {
	for _, ref := range r.refs {
		if ref.kind == kind && ref.branch == branch {
			return ref.Object
		}
	}
	return ""
}

// ForgetUnmerged deletes the record of work that was accepted but is not in
// commit's history, so that it is reviewed again if it comes back. It also deletes
// that of an import, which is no longer needed once a commit was sent.
func (r Record) ForgetUnmerged(ctx context.Context, repo git.Repo, commit string) error {
	var remove []string
	for _, ref := range r.refs {
		if ref.kind == imported {
			remove = append(remove, ref.Name)
		}
		if ref.kind != accepted {
			continue
		}
		merged, err := repo.IsAncestor(ctx, ref.Object, commit)
		if err != nil {
			return err
		}
		if !merged {
			remove = append(remove, ref.Name)
		}
	}
	return repo.UpdateRefs(ctx, nil, remove)
}

// RecordSent records that src was sent to a project. If old is a record of
// another copy of it, which no longer exists, that is deleted.
func RecordSent(ctx context.Context, src Source, instance, project string, old *Record) error {
	ref := RefPrefix(instance, project) + sent + "/" + src.Branch
	var remove []string
	if old != nil {
		for _, r := range old.refs {
			if r.Name != ref {
				remove = append(remove, r.Name)
			}
		}
	}
	// Not in one step: on most Macs, refs whose names differ only in case are the
	// same file, which git cannot both delete and create.
	if err := src.Repo.UpdateRefs(ctx, nil, remove); err != nil {
		return err
	}
	return src.Repo.UpdateRefs(ctx, []git.Ref{{Name: ref, Object: src.Commit}}, nil)
}

// AcceptedRef returns the ref that records what was accepted of a project's
// branch.
func AcceptedRef(instance, project, branch string) string {
	return RefPrefix(instance, project) + accepted + "/" + branch
}
