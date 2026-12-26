<!-- release: 0.24.0 -->
Safe by Default, Runs Anywhere: the CLI is now the kubectl plugin kmoot, and an install needs only Docker, kubectl and a model server.

### Breaking changes
- The CLI is the kubectl plugin kmoot, with no alias for the old name. Run `kubectl kmoot <command>`; the binary is `kubectl-kmoot`. Update scripts to match.
- Environment variables now start with `KMOOT_`, and the old names are not read. Rename them in your shell profile and CI.
- The saved sign-in folder is now `kmoot`. Sign in again with `kubectl kmoot login`.
- In `crew init`, `--archetype` now names the CrewArchetype the crew runs on. Use `--template kubernetes-reader` or `--template coordinator` to pick the scaffold shape.
- A scaffolded Crew names its scheduling policy in `spec.schedulingPolicyRef`, and the policy no longer names a crew. Apply new scaffolds to Kubemoot 0.99 or later.

### New
- `install --mode demo|production` picks the install profile. Demo is the default.
- `install` fetches its own pinned, checksum-checked copies of helm and kind.
- `install` asks the registry whether the release has an image for your processor, so arm64 clusters are no longer refused outright.
- `prompt show` prints an agent's effective prompt with its layers, and `archetype list` shows the installed archetypes.
- New crews and agents are scaffolded with prompts in markdown files.
- Tab completion works through `kubectl kmoot`, with the `kubectl_complete-kmoot` helper linked on your PATH.

### Fixed
- `conversation export` through the report service uses HTTPS and verifies the service's certificate before sending your token.
- `install` ends only when the crew's door can take a question.
- `install` reads a registry on plain HTTP over plain HTTP.
- `uninstall` finishes even when the cleanup hook's image cannot be pulled.
- A crafted archive cannot write outside its folder on Windows.
