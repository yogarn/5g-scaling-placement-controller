"""Select the median repetition of one arm by V over the whole run.

Usage: python3 select_repetition.py <arm folder r1> <arm folder r2> <arm folder r3> ...  (one folder per repetition, in order)

Rule (PLAN/aturan-pemilihan-data-20261212.md):
  1. compute V over the whole run for each repetition, rounded to 2 decimals;
  2. sort from small to large;
  3. take the repetition in the middle (3rd of 5);
  4. if other repetitions have the same middle V, take the lowest repetition number among them.
"""
import sys
from common import read_requests


def v_whole_run(folder):
    n = violating = 0
    for r in read_requests(folder):
        n += 1
        violating += r['violated']
    return round(100 * violating / n, 2)


values = [(v_whole_run(f), i + 1) for i, f in enumerate(sys.argv[1:])]
ordered = sorted(values)
middle = ordered[len(ordered) // 2][0]
chosen = min(i for v, i in values if v == middle)

print('rank | repetition | V (%)')
for k, (v, i) in enumerate(ordered, 1):
    print(f"{k} | r{i} | {v:.2f}{'  <- selected' if i == chosen else ''}")
