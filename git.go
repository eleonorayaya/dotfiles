package main

import "github.com/mole-squad/shizuku/programs/git"

func gitOptions() git.Options {
	return git.Options{
		GlobalIgnores: []string{
			".worktrees/",
			".claude/settings.local.json",
			"**/.claude/settings.local.json",
		},
		Identities: []git.Identity{{
			Name:  "personal",
			Email: "dev@tennyson.io",
			RemotePatterns: []string{
				"https://github.com/eleonorayaya/**",
				"git@github.com:eleonorayaya/**",
				"ssh://git@github.com/eleonorayaya/**",
			},
		}},
	}
}
