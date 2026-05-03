# dotsmiles

A small Go CLI for managing dotfiles by copying (not symlinking) and optionally
rendering them through Go's `text/template`.

I generated this to do exactly all I've needed for dotfiles management since 2002 without any additional crap that I don't need.

## Layout

- `$DOTFILES_DIR` (default `~/.dotfiles`) holds tracked source files, organized
  by *group* (e.g. `nvim/`, `home/`, `git/`).
- `$DOTFILES_DIR/dotsmiles.db` is a YAML index mapping each repo source to its
  installed destination, with a hash and a `template` flag.
- `~/.local/dotsmiles/config.yaml` holds template data under a top-level `data:`
  key. Values are substituted into files where `template: true`.

## Build

```sh
go build -o dotsmiles .
```

## Commands

```
dotsmiles [-n] <command> [args...]
```

- `add <path>... [--group NAME] [--no-template]` — copy a file or directory into
  the repo and start tracking it. Default group is `home`. Templates are on by
  default; pass `--no-template` for files containing literal `{{`.
- `remove <path>...` — stop tracking and delete the repo copy.
- `apply` — render every tracked file and write it to its destination. Skips
  files that already match.
- `save` — pull changes back from installed files into the repo. For non-template
  files this is a straight copy; for templates it opens `nvim -d` to reconcile
  the installed file against the template, then re-renders. For tracked
  directories, prompts on untracked files to track / ignore / skip.
- `diff` — show diffs between rendered templates and the installed files.
- `edit <path>` — open the repo source and `config.yaml` in `nvim`, then
  re-apply when you exit.

`-n` / `--dry-run` prints what would happen without touching files.

## Typical workflow

```sh
# start tracking
dotsmiles add ~/.gitconfig --group git
dotsmiles add ~/.config/nvim --group nvim

# edit template values, then push them out
$EDITOR ~/.local/dotsmiles/config.yaml
dotsmiles apply

# you tweaked an installed file directly — pull it back into the repo
dotsmiles save

# preview before applying
dotsmiles -n apply
dotsmiles diff
```

## Notes

- Paths are stored as `~/...` in the DB and expanded on use.
- If you `add` a symlink that points into the repo, dotsmiles replaces the
  symlink with a real file copy and records the existing repo path as its
  source.
- Templates use `missingkey=error`, so any `{{ .Foo }}` that isn't present in
  `config.yaml` is a hard failure.
