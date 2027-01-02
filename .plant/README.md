# .plant

A file here named after a plant of `tools/ci/hostile_plants.py` (`python3 tools/ci/hostile_plants.py --list`) is applied by the `hostile-plants` workflow before the hostile tests run, in that job's checkout
only. The run is then red: the proof that the test catches that fault (A2323). Remove the file for the green run. The directory holds no plant when the PR is ready to merge.
