#!/usr/bin/env python3
"""Run parity inventory, generated-table and PRD verification."""
from pathlib import Path
import runpy
runpy.run_path(str(Path(__file__).resolve().parents[2] / 'docs/parity/tools/verify_parity.py'), run_name='__main__')
