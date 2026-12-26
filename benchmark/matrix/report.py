"""BEN-35 (REQ-TST-012): one report of the two coverage maps (matrix rows and S1 to S44 stories). 'Named' means a case or test is named for it, NOT that it passed on any head; pass results come only from a run ID. SYNTHETIC."""
from typing import Any

from benchmark.matrix import matrix, stories


def build(rows_doc: dict[str, Any], stories_doc: dict[str, Any]) -> dict[str, Any]:
    row_gap = matrix.uncovered(rows_doc)
    story_gap = stories.uncovered(stories_doc)
    return {
        "meaning": "named, not passed: no run ID is attached, so nothing here claims a pass",
        "rows": {"total": len(rows_doc["rows"]), "named": len(rows_doc["rows"]) - len(row_gap), "uncovered": row_gap},
        "stories": {"total": len(stories_doc["rows"]), "named": len(stories_doc["rows"]) - len(story_gap), "uncovered": story_gap},
        "run_ids": [],
    }


def main() -> None:
    import json

    print(json.dumps(build(matrix.load(), stories.load()), indent=1))


if __name__ == "__main__":
    main()
