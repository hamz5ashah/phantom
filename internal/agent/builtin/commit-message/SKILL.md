---
name: commit-message
description: Write a clear git commit message or pull request description from the changes. Use when asked for a commit message, PR description or changelog entry.
---
# Commit message

1. If run_command is available, run `git status` and `git diff` (or `git diff --staged`). Otherwise ask the user to paste the diff.
2. Subject line: imperative mood, under 72 characters, says what changed.
3. Body: why the change was needed and anything a reviewer should know. Wrap at about 72 characters.
4. Do not invent changes that are not in the diff. Do not run `git commit` unless the user asks.
