---
name: refactor
description: Make a behavior-preserving cleanup of code in the workspace, in small verified edits. Use when asked to refactor, tidy or simplify code.
---
# Refactor

1. Read the target code and any tests that cover it.
2. Make one small change at a time with edit_file, keeping behavior identical.
3. If run_command is available, run the project's tests after each change and stop if they fail.
4. Finish with a list of what changed and why.
