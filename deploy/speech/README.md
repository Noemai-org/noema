# Speech provider deployment data

Read by `noema_model.providers.speech` (A1070, moved out of the package with no value change).

- `locales.json`: the configured locales, in the order reports use.
- `intron_locales.json`: each locale's code on the provider's wire.
- `capability_matrix.json`: what each speech provider is shown to support.

`NOEMA_CONFIG_ROOT` names the directory that holds `deploy/` and `benchmark/` when the code does not run from a repository checkout.
