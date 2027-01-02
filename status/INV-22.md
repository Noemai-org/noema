
# Session 2027-01-02 · INV-22 (BO1): SR NOT READY on noema#2135
- Fixed: links are resolved through every chain (`os.path.realpath`) and compared with the realpath of each protected root; the chain `alias -> benchmark`, `probe -> alias/hidden/x` is a test (red commit first), with a two-alias chain and a harmless link to the parent. Ancestor binds: this PR says in its docstring that it reports none; noema#2148 flags them unless a tmpfs covers the hidden path (R40), because flagging them here would fail the repository test on main's own compose files.
