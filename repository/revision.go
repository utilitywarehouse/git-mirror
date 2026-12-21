package repository

import (
	"context"
	"fmt"
	"strings"
)

const (
	branchRefPrefix = "refs/heads/"
	tagRefPrefix    = "refs/tags/"
)

// resolveRevision resolves a caller supplied revision to a full commit hash.
// It accepts full commit hashes, HEAD, explicit branch/tag refs, and short
// branch or tag names. Short names are looked up only in refs/heads and
// refs/tags so Git's short-name lookup can never select other namespaces such
// as refs/pull. Full commit hashes are resolved whenever the commit object
// exists locally, including objects not reachable from any branch or tag.
func (r *Repository) resolveRevision(ctx context.Context, ref string) (string, error) {
	if ref == "" {
		return "", fmt.Errorf("revision cannot be empty")
	}
	if strings.HasPrefix(ref, "-") {
		return "", fmt.Errorf("invalid revision %q", ref)
	}

	if IsFullCommitHash(ref) {
		return r.resolveCommitHash(ctx, ref)
	}

	if ref == "HEAD" {
		return r.revParseCommit(ctx, ref)
	}

	if strings.HasPrefix(ref, "refs/") {
		if !strings.HasPrefix(ref, branchRefPrefix) && !strings.HasPrefix(ref, tagRefPrefix) {
			return "", fmt.Errorf("unsupported ref namespace in revision %q", ref)
		}
		return r.resolveFullRef(ctx, ref)
	}

	return r.resolveShortRef(ctx, ref)
}

func (r *Repository) resolveCommitHash(ctx context.Context, hash string) (string, error) {
	objType, err := r.git(ctx, nil, "", "cat-file", "-t", hash)
	if err != nil {
		return "", fmt.Errorf("revision %q not found: %w", hash, err)
	}
	if objType != "commit" {
		return "", fmt.Errorf("revision %q is not a commit", hash)
	}
	return strings.ToLower(hash), nil
}

func (r *Repository) resolveFullRef(ctx context.Context, ref string) (string, error) {
	if _, err := r.git(ctx, nil, "", "check-ref-format", ref); err != nil {
		return "", fmt.Errorf("invalid revision %q", ref)
	}
	return r.revParseCommit(ctx, ref)
}

func (r *Repository) resolveShortRef(ctx context.Context, ref string) (string, error) {
	branchRef := branchRefPrefix + ref
	if _, err := r.git(ctx, nil, "", "check-ref-format", branchRef); err != nil {
		return "", fmt.Errorf("invalid revision %q", ref)
	}

	tagRef := tagRefPrefix + ref
	branchExists, err := r.refExists(ctx, branchRef)
	if err != nil {
		return "", err
	}
	tagExists, err := r.refExists(ctx, tagRef)
	if err != nil {
		return "", err
	}

	switch {
	case branchExists && tagExists:
		return "", fmt.Errorf("ambiguous revision %q matches both %s and %s", ref, branchRef, tagRef)
	case branchExists:
		return r.revParseCommit(ctx, branchRef)
	case tagExists:
		return r.revParseCommit(ctx, tagRef)
	default:
		return "", fmt.Errorf("revision %q not found", ref)
	}
}

func (r *Repository) refExists(ctx context.Context, ref string) (bool, error) {
	if _, err := r.git(ctx, nil, "", "show-ref", "--verify", "--quiet", ref); err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		return false, nil
	}
	return true, nil
}

func (r *Repository) revParseCommit(ctx context.Context, ref string) (string, error) {
	hash, err := r.git(ctx, nil, "", "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("revision %q does not resolve to a commit: %w", ref, err)
	}
	return hash, nil
}
