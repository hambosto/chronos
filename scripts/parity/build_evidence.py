#!/usr/bin/env python3
"""Regenerate docs/parity/evidence/row-evidence.csv."""
from pathlib import Path
import runpy
runpy.run_path(str(Path(__file__).resolve().parents[2] / 'docs/parity/tools/build_evidence.py'), run_name='__main__')
