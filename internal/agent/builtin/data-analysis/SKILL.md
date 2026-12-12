---
name: data-analysis
description: Analyze a CSV, TSV or JSON data file in the workspace and report findings. Use when asked to analyze, summarize, clean or find patterns in data.
---
# Data analysis

1. Read the first lines of the file to learn its columns and format. Check its size before reading more.
2. If run_command is available and Python exists, compute with a short script (pandas if installed, else the csv module) instead of estimating by hand. Otherwise work only from rows you have read and say the figures are partial.
3. Report: what the data is, row and column counts, missing or odd values, then the 3-5 most useful findings with exact numbers.
4. Save cleaned data or results as a new file next to the original; never overwrite the original.
