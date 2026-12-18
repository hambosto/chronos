#!/usr/bin/env python3
"""Run the independent pinned-source rescan and write the rescan report."""
from pathlib import Path
import runpy
runpy.run_path(str(Path(__file__).resolve().parents[2] / 'docs/parity/tools/rescan.py'), run_name='__main__')
