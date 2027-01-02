<!-- Copyright 2026 Khris Richardson -->
<!-- SPDX-License-Identifier: Apache-2.0 -->

# First steps and the weekly run

This sets up [`pins`](../modules/khrisrichardson/khres/cmd/pins) in a repository
of your own, and then the run that keeps it current. `pins` finds the versions
that your files pin, moves them to newer ones that your rules allow, and raises
them past known vulnerabilities.

You need the Dagger CLI that the [root README](../README.md#getting-started)
names, and a GitHub token in `GITHUB_TOKEN`. The token needs no permission.

## Install

`COMMIT` is the one that the notes of
[a release](https://github.com/khrisrichardson/khres/releases) name. The second
module is for a repository with a `go.mod`:

```bash
at=github.com/khrisrichardson/khres/modules
dagger install "$at/khrisrichardson/khres/cmd/pins@$COMMIT"
dagger install "$at/golang/go/cmd/generate@$COMMIT"
```

Then edit `dagger.toml` to read as below, with that commit for `$COMMIT`. The
comment after each source is its marker. With it, the weekly run moves these
modules too. `dagger install` writes none, and nothing looks up a module without
one. Keep to the commit of a release: of one that no tag names, the run can't
tell what is newer, and ends as "could not run".

```toml
[modules.pins]
source = "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/cmd/pins@$COMMIT" # pin: pkg:github/khrisrichardson/khres
check.skip = ["advisories/stale"]

[modules.pins.settings]
githubToken = "env://GITHUB_TOKEN"

[modules.go-generate]
source = "github.com/khrisrichardson/khres/modules/golang/go/cmd/generate@$COMMIT" # pin: pkg:github/khrisrichardson/khres

[modules.go-generate.settings]
movedElsewhere = true
```

- `check.skip` leaves out a check that asks the vulnerability databases each
  time, and so fails from the next day on with nothing changed here.
- Without `githubToken`, nothing on GitHub is looked up.
- `movedElsewhere` leaves the Go requirements to `pins`, which goes by your
  rules. `go-generate` then only tidies.

Dagger says nothing of a setting that a module doesn't have, so check the
spelling.

## Mark what you pin

A marker says which package a version is of. It stands beside the version, or in
a Dockerfile on the line above:

| What is pinned         | How it is written                                                                                                   |
| :--------------------- | :------------------------------------------------------------------------------------------------------------------ |
| An npm package         | `prettier: 3.3.0 # pin: pkg:npm/prettier`                                                                           |
| A GitHub Action        | `uses: actions/checkout@<commit> # pin: pkg:github/actions/checkout`                                                |
| An image               | `image: docker.io/library/nginx:1.27.3@sha256:<digest> # pin: pkg:oci/nginx?repository_url=docker.io/library/nginx` |
| A tag of a GitHub repo | `tool: v1.4.0 # pin: pkg:github/example/tool`                                                                       |

The first tries often go wrong in the same ways:

- an Action by its tag, as `actions/checkout@v4`: write the full commit;
- an image without its registry, as `nginx:1.27.3`: write
  `docker.io/library/nginx`;
- an image without its digest: it is looked up, and never moves.

A direct requirement of a `go.mod` needs no marker. Crates, Wolfi packages,
files of a release and other Git servers have
[forms of their own](../modules/khrisrichardson/khres/cmd/pins/README.md#what-apply-confirms).

This names each marker that can't be read, and what to write:

```bash
dagger check pins/markers
```

## Say what may move

`update-policy.yaml`, at the root, says which versions each pin may move to:

```yaml
packageRules:
- description: The checks of a pull request run these, so they show any break.
  matchDepNames:
  - pkg:github/**
  - pkg:npm/**
  allowedVersions: "*"
```

A pin that no rule names moves to patches only. That holds for the modules of
this repository too: below version 1 a new feature moves the minor version, so
without a rule such as the one above they stay behind. Each name in a rule has
to match a pin, or `pins/update-policy` fails.
[The rules](../modules/khrisrichardson/khres/cmd/pins/README.md#what-a-pin-may-move-to)
can also hold a pin back, make releases wait longer, or leave a pin to something
else.

An image, or a file of a release, moves only when a rule says who signs it, or
that nobody has to. Any YAML file can hold the rules, such as `signatures.yaml`:

```yaml
apiVersion: v1alpha1
kind: ImageVerificationConfig
rules:
# These are taken on the registry's word.
- image: docker.io/library/*
  skip: true
```

[`cosign-validate`](../modules/sigstore/cosign/README.md#cosign-validate) says
how a rule names a signer, and checks every image you pin against them.

## The first run

Before this run, `dagger check` reports `advisories-age`, `advisories-edited`,
`held-fixes` and `floors/stale` as "could not run". They read `advisories.json`,
which the first command writes:

```bash
dagger generate pins/advisories -y
dagger generate pins/floors -y
dagger generate go-generate/tidy -y
dagger check
```

`floors` raises each pin that has a known vulnerability, and `tidy` brings
`go.sum` in line with what it raised. Commit what they wrote, `advisories.json`
and `dagger.lock` included.

## The weekly run

Run this on a schedule, from a clean checkout, and open a pull request with what
it leaves:

```bash
set -e
reports=$(mktemp -d)

dagger call pins lookup report export --path "$reports/pins.json"
apply=(dagger call pins apply --report "$reports/pins.json")
outcome=$("${apply[@]}" outcome)
"${apply[@]}" reason
echo
"${apply[@]}" held
echo
"${apply[@]}" changes export --path .

dagger call pins lookup-requirements report export --path "$reports/go.json"
require=(dagger call pins apply-requirements --report "$reports/go.json")
required=$("${require[@]}" outcome)
"${require[@]}" reason
echo
"${require[@]}" changes export --path .

git checkout dagger.lock
dagger generate pins/advisories -y
dagger generate pins/floors -y
dagger generate go-generate/tidy -y

echo "pins: $outcome, requirements: $required"
dagger check
test "$outcome $required" = "clean clean"
```

- **Read the outcome.** These calls exit 0 also when a registry didn't answer or
  a version was refused. Only `clean` means that every pin was judged, which is
  what the last line asks. The pins that could be judged have moved by then, so
  the pull request is worth opening either way.
- **Open it when the script fails, too.** The last two lines fail when a check
  does, or when an outcome isn't `clean`, and a scheduled job usually skips what
  follows a step that failed. Have yours open the pull request all the same, so
  that whoever reviews it sees what moved and what failed.
- **`held`** names each version that waits, and for what. That is no fault.
- **Ask before writing.** A report fits the files it was made from. Once its
  changes are written, `apply` refuses it.
- **Keep the order.** `floors` reads the `advisories.json` that is there, so
  before `advisories` it would go by last week's, and say nothing of it.
- **`git checkout dagger.lock`** drops the commit of every tag that the lookup
  read. Dagger would take a tag's commit from there the next time.

Other modules have a place in that order, when you use them:
`go-generate/replaces` and `pins/server-versions` before `pins/advisories`,
`vuln-transform/accepted` after `tidy`, and the formatters last.
