package transfer

import (
	"context"
	"slices"
	"strings"

	"github.com/anthonygrimes/paddock/internal/git"
	"github.com/anthonygrimes/paddock/internal/projectname"
)

// The kinds of refs in a record. Each has one for a branch: <kind>/<branch>.
const (
	sent     = "sent"
	accepted = "accepted"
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
	Sent string
	// Known are the commits that were sent or accepted. The host's repository has
	// all of them.
	Known []string
	refs  []recordRef
}

type recordRef struct {
	git.Ref
	kind   string // "sent" or "accepted"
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
		if (kind == sent || kind == accepted) && !slices.Contains(rec.Known, ref.Object) {
			rec.Known = append(rec.Known, ref.Object)
		}
	}
	return rec, rec.Sent != "", nil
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
// commit's history, so that it is reviewed again if it comes back.
func (r Record) ForgetUnmerged(ctx context.Context, repo git.Repo, commit string) error {
	var remove []string
	for _, ref := range r.refs {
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
