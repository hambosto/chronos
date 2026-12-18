#!/usr/bin/env python3
"""Regenerate all parity inventory CSVs in docs/parity/ (implementation lives with the inventories)."""
from pathlib import Path
import runpy
runpy.run_path(str(Path(__file__).resolve().parents[2] / 'docs/parity/tools/generate_inventories.py'), run_name='__main__')
