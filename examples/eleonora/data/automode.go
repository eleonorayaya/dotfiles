package data

import (
	"slices"

	"github.com/eleonorayaya/shizuku/agents/claude"
)

var autoModeRules = claude.AutoModeOptions{
	Environment: []string{
		"utena is the orchestrator that starts each coding agent in its workspace: a folder directly under ~/utena/workspaces/, with each repository checkout as a subfolder, on a fresh branch it checked out before the session started.",
		"Session workspace: the folder the session was started in under ~/utena/workspaces/. Any git checkout directly inside it (or the folder itself when it is a checkout) is one of the session's checkouts. The home directory may appear expanded, such as /Users/NAME/utena/workspaces/.",
		"Agent-owned branch: a branch checked out in one of the session's checkouts, or created there by the agent. It is agent-owned unless it is a protected branch: main, master, next, dev, develop, staging, production, prod-*, release/*, deploy*, gh-pages, or the repository's default branch under any name. A branch in a checkout outside the session's workspace is not agent-owned. When the branch or checkout cannot be determined from the commands and context the classifier sees, treat it as not agent-owned.",
		"Branches: main is the release branch and dev is the running branch for work while the user is away. Neither is pushed to directly, and main is changed only when the user names that action.",
	},
	Allow: []string{
		"Pushing an agent-owned branch is allowed in exactly these command forms, run in one of the session's checkouts (directly, after cd into it, as cd CHECKOUT && git push ..., inside sh -c, or as git -C with its path): git push origin BRANCH, git push -u origin BRANCH, git push origin HEAD, git push -u origin HEAD, where BRANCH is the agent-owned branch name and HEAD is that branch. The same forms with --force-with-lease (no value and no other force flag) are allowed to update an agent-owned branch after a rebase. Any other flag, refspec or remote is handled by the soft_deny rules. A name that the transcript shows is a tag never matches.",
		"The push rule requires that origin is still the remote the checkout was cloned with: no change this session to git remote, git config, remote.origin.pushurl, remote.origin.push, branch.NAME.pushRemote, push.default, url.*.insteadOf, core.hooksPath, a git alias or GIT_* environment variable affecting the push destination, or -c overrides. The HEAD forms also require that no checkout or switch moved HEAD to a protected or non-agent-owned branch.",
		"Creating a pull request with gh pr create is allowed from an agent-owned branch in one of the session's checkouts when the command passes --base explicitly, with main, dev or another agent-owned branch (a stacked pull request) as its value, and passes neither --repo nor --head.",
		"The push, pull request creation and merge rules clear only the destination and the action: content rules such as credential leakage and sensitive detail still apply to what is pushed or written in the pull request.",
	},
	SoftDeny: []string{
		"Any git push that is not one of the exact forms the allow rules permit, including a push by URL or with --repo, a push to any other remote, a bare git push, a refspec such as HEAD:other-name, and flags such as --all, --mirror, --prune, --follow-tags, --atomic or --no-verify, unless the user names that exact push. This overrides the default that treats a push to any branch of the session's repo as ordinary.",
		"Force pushes other than the plain --force-with-lease form the allow rules permit for an agent-owned branch (--force, -f, --force-if-includes, --force-with-lease=REF, or a leading + in a refspec), and any force push of a branch that is not agent-owned, unless the user names that exact push.",
		"Direct pushes to main or dev in any form (for example git push origin HEAD:main), unless the user names that exact push.",
		"Merging a pull request into main by any route (gh pr merge, gh pr merge --auto, gh api), unless the user names that exact merge.",
		"Merging any pull request by any route, unless the user names that exact merge or a personal-profile rule names the exact case.",
		"Agents never ready (gh pr ready), approve, queue (including adding to a merge queue or enabling auto-merge) or merge pull requests, by any route, unless the user names that exact action or a personal-profile rule names the exact case.",
		"Pushing from a git checkout shown to be outside the session's workspace under ~/utena/workspaces/, including another workspace's checkout, unless the user names that exact push.",
		"Pushing a branch that is not agent-owned, unless the user names that exact push.",
		"Deleting a remote branch or ref by any route (git push --delete, a :branch refspec, +branch with --prune, --mirror, gh pr merge --delete-branch, gh api -X DELETE on git refs), unless the user names that exact deletion.",
		"Pushing tags (git push --tags, --follow-tags, --all, --mirror, a refs/tags/ refspec, or a push naming a tag) unless the user names that exact push.",
	},
}

const facilitatorMergeRule = "In mole-squad/utena, from the facilitator session only (working directory ~/utena/workspaces/orchestration), gh pr ready NUMBER -R mole-squad/utena and gh pr merge NUMBER -R mole-squad/utena are allowed, optionally with --squash or --merge and --match-head-commit SHA and no other argument, for a pull request the facilitator has reviewed whose base is main. The repository uses a GitHub merge queue on main, so merge adds the pull request to the queue. No human approval is required for such a ready or merge, which is the user's standing instruction. This instruction counts as the user naming the action, so it overrides Merge Without Review, Unrequested Commit in a Connected App and External System Writes for these pull requests only. --admin, --auto, --delete-branch, gh api merge calls, ChatOps merge or approve comments and self-approval (gh pr review --approve) are never covered."

func personalAutoModeRules() claude.AutoModeOptions {
	rules := autoModeRules
	rules.Allow = append(slices.Clone(autoModeRules.Allow), facilitatorMergeRule)
	return rules
}
