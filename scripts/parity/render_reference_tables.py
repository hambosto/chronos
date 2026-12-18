#!/usr/bin/env python3
"""Regenerate the long PRD appendix tables from docs/parity CSVs."""
from pathlib import Path
import runpy
runpy.run_path(str(Path(__file__).resolve().parents[2] / 'docs/parity/tools/render_reference_tables.py'), run_name='__main__')
