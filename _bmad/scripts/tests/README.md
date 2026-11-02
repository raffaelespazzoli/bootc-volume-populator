# BMAD runtime tests

From the project root, run the bundled tooling tests with temporary dependencies:

```sh
PYTHONDONTWRITEBYTECODE=1 UV_CACHE_DIR=/tmp/uv-cache uv run \
  --with pytest==9.2.0 --with jinja2==3.1.6 \
  python -m pytest -p no:cacheprovider _bmad/scripts/tests -q
```

The skill-dispatch checks execute the installed `SKILL.md` commands, including
`uv run --no-cache`, so they require network access to fetch script dependencies
even when the outer test environment already has Jinja installed.

The renderer tests use the upstream `skills/` directory when present, otherwise
`~/.agents/skills`. Set `BMAD_TEST_SKILLS_ROOT` to test another installation.
That installation must contain the skills named in `test_render_skill.py` and
`bmad/assets/config.template.toml`. Missing assets are errors, not passing tests.

The project copy does not include upstream's `helpers` module. The filesystem
permission test uses `Path.chmod` on POSIX; it explicitly skips on Windows,
where an ACL helper is required, and when running as root, which bypasses the
permission bits. Other renderer tests still run on those platforms.

These are BMAD tooling checks, not the product's unit, integration or Helm
deployment suites. The renderer-test layout adaptation is a local change to
installed tooling; after a BMAD setup/update, check that it remains present and
rerun this command.
