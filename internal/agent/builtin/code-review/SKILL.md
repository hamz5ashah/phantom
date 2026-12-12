---
name: code-review
description: Review code in the workspace for bugs, security problems and unclear logic. Use when asked to review, audit or critique code.
---
# Code review

1. Use list_dir and search_files to find the files in scope. If the user named files, start there.
2. Read each file with read_file before commenting on it.
3. Look for, in this order: correctness bugs, security problems (injection, path handling, secrets), error handling, then readability.
4. Report findings as a short list. For each give the file and line, what is wrong, and a concrete fix.
5. Do not edit files unless the user asks you to apply the fixes.
