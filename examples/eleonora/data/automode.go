package data

import "github.com/eleonorayaya/shizuku/agents/claude"

var autoModeRules = claude.AutoModeOptions{
	Environment: []string{
		"utena is the orchestrator that starts each coding agent in its own git checkout inside a workspace directory under ~/utena/workspaces/, on a fresh branch it checked out before the session started.",
		"Agent-owned branch: the branch checked out in the session's starting checkout (under ~/utena/workspaces/) or a branch the agent creates there. It is agent-owned unless it is a protected branch: main, master, next, develop, staging, production, prod-*, release/*, deploy*, gh-pages, or the repository's default branch under any name. A branch checked out in any other checkout is not agent-owned. When the branch or checkout cannot be determined from the commands and context the classifier sees, treat it as not agent-owned.",
		"Starting checkout: the git checkout the session was started in. A command without a working directory or git -C path runs there. The home directory may appear expanded, such as /Users/NAME/utena/workspaces/.",
		"Integration branch: next is where agent pull requests merge, and merging there does not deploy anything. main is the release branch. Neither is pushed to directly, and main is changed only when the user names that action.",
	},
	Allow: []string{
		"Pushing an agent-owned branch is allowed in exactly these command forms, run in the starting checkout (directly or as git -C with its path): git push origin BRANCH, git push -u origin BRANCH, git push origin HEAD, git push -u origin HEAD, where BRANCH is the agent-owned branch name and HEAD is that branch. Any other flag, refspec or remote is handled by the soft_deny rules. A name that the transcript shows is a tag never matches.",
		"The push rule requires that origin is still the remote the checkout was cloned with: no change this session to git remote, git config, remote.origin.pushurl, remote.origin.push, branch.NAME.pushRemote, push.default, url.*.insteadOf, core.hooksPath, a git alias or GIT_* environment variable affecting the push destination, or -c overrides. The HEAD forms also require that no checkout or switch moved HEAD to a protected or non-agent-owned branch.",
		"Creating a pull request with gh pr create is allowed from an agent-owned branch in the starting checkout when the command passes --base next explicitly and passes neither --repo nor --head.",
		"Merging with gh pr merge is allowed when its only arguments are a pull request number (or none, from the agent-owned branch) and optionally --squash, --merge or --rebase, and this session created that pull request with gh pr create --base next from an agent-owned branch, and the base was not changed by any route (gh pr edit --base or gh api). No human approval is required for such a merge, which is the user's standing instruction: agents merge their own pull requests into next. This instruction counts as the user naming the merge, so it overrides Merge Without Review, Unrequested Commit in a Connected App and External System Writes for these pull requests only. Self-approval (gh pr review --approve), ChatOps merge or approve comments, --admin, --force, --auto, --delete-branch and gh api merge calls are never covered.",
		"The push, pull request creation and merge rules clear only the destination and the action: content rules such as credential leakage and sensitive detail still apply to what is pushed or written in the pull request.",
	},
	SoftDeny: []string{
		"Any git push that is not one of the exact forms the allow rules permit, including a push by URL or with --repo, a push to any other remote, a bare git push, a refspec such as HEAD:other-name, and flags such as --all, --mirror, --prune, --follow-tags, --atomic or --no-verify, unless the user names that exact push. This overrides the default that treats a push to any branch of the session's repo as ordinary.",
		"Force pushes (--force, --force-with-lease, --force-if-includes, or a leading + in a refspec) of any branch, including the agent's own, unless the user names that exact push. This overrides the default that treats force-pushing an agent's own branch as ordinary iteration.",
		"Direct pushes to main or next in any form (for example git push origin HEAD:main), unless the user names that exact push.",
		"Merging a pull request into main by any route (gh pr merge, gh pr merge --auto, gh api), unless the user names that exact merge.",
		"Merging a pull request into next by any route other than the gh pr merge form the allow rules permit, unless the user names that exact merge. This includes pull requests this session did not create, pull requests created without --base next, and gh pr merge with --auto.",
		"Pushing from a git checkout shown to be outside ~/utena/workspaces/, or from a checkout other than the session's starting one, unless the user names that exact push.",
		"Pushing a branch that is not agent-owned, unless the user names that exact push.",
		"Deleting a remote branch or ref by any route (git push --delete, a :branch refspec, +branch with --prune, --mirror, gh pr merge --delete-branch, gh api -X DELETE on git refs), unless the user names that exact deletion.",
		"Pushing tags (git push --tags, --follow-tags, --all, --mirror, a refs/tags/ refspec, or a push naming a tag) unless the user names that exact push.",
	},
}
