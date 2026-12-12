---
name: write-tests
description: Write or extend automated tests for code in the workspace. Use when asked to add tests, improve coverage or reproduce a bug with a test.
---
# Write tests

1. Find the code under test and any existing tests (list_dir, search_files). Match the project's test framework and file naming.
2. Read the code and note its inputs, outputs, edge cases and error paths.
3. Write tests for the normal case, edge cases (empty, large, invalid input) and each error path. Use clear test names.
4. Put them in the project's usual test location with write_file or edit_file.
5. If run_command is available, run the tests and fix failures in the tests first; only change the code under test if you found a real bug, and say so.
