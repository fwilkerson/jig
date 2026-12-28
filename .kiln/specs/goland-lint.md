# goland-lint: have jig init set up golangci-lint in GoLand

## Goals

- A project that is open in GoLand shows what jig's linters find, after `jig init` and with no step by hand. The
  developer reads code in GoLand. There they saw "no linters enabled" instead, however often they set it up.
- The README tells the user of another editor which config to give it.

## Acceptance tests

### 1. GoLand has no setting yet

- **Given**: a project with a directory `.idea` and no `.idea/golinter.xml`.
- **When**: the developer runs `jig init`.
- **Then**: the file names `.config/jig/golangci.yml` as the config, and has all linters run, not only fast ones.
  `jig init` says that it wrote the file.

### 2. GoLand uses another config

- **Given**: a `.idea/golinter.xml` that names `.golangci.yml`, or none, and also holds other settings, such as to
  format on save.
- **When**: the developer runs `jig init`.
- **Then**: the file is as in test 1, and its other settings are as they were.

### 3. GoLand uses jig's config already

- **Given**: a `.idea/golinter.xml` that names jig's config, with or without only the fast linters.
- **When**: the developer runs `jig init`.
- **Then**: `.idea/golinter.xml` stays as it is, byte for byte, and `jig init` does not name it.

### 4. No GoLand

- **Given**: a project without `.idea`.
- **When**: the developer runs `jig init`.
- **Then**: there is still no `.idea`, and `jig init` says nothing of it.

### 5. A file that jig cannot read

- **Given**: a `.idea/golinter.xml` that is no valid XML.
- **When**: the developer runs `jig init`.
- **Then**: the file stays, the rest of `jig init` does its work, and what is left to do names the setting. The same
  holds for the profile of test 7.

### 6. The check

- **Given**: any of these projects.
- **When**: someone runs `jig check`.
- **Then**: it says nothing of `.idea`, which is one developer's own and often not in git.

### 7. GoLand has golangci-lint off

- **Given**: a project with a directory `.idea`, whose `.idea/inspectionProfiles/Project_Default.xml` is missing, or
  says nothing of the inspection `GoLinter` and has others. `.idea/golinter.xml` may name jig's config already.
- **When**: the developer runs `jig init`.
- **Then**: the profile has `GoLinter` on, each other line of it is as it was, and `jig init` says that it wrote the
  file. A profile that says on or off for `GoLinter` stays as it is, byte for byte, and `jig init` does not name it.

## Constraints

- **Only what makes GoLand show jig's linters is jig's**: the choice of config, whether all linters run, and that the
  inspection is on where the developer has not said. Which golangci-lint GoLand starts, and whether it formats on save,
  stay the developer's.
- **A project that uses another inspection profile keeps it as it is.** `profiles_settings.xml` says so, and GoLand then
  ignores `Project_Default.xml`.
- **A profile that jig starts has GoLand's defaults for all else.** GoLand itself would start it as a copy of the IDE's
  current profile, which jig does not read.
- **jig changes the file only where it does not name jig's config.** So a developer who then wants only fast linters
  keeps that.
- **`.idea` counts only at the root of the repository**, where `jig init` runs.
- **Keep GoLand in one place of the code**, easy to take out, since the developer may change editors.
- Facts, from GoLand 2026.3 with its plugin go-linter 263.7307.112, on 2026-12-28:
  - The plugin takes one config file, and runs `golangci-lint run --fast-only -c <file>` unless told otherwise. A
    project's `.golangci.yml` holds only its own rules, since jig's are in `.config/jig/golangci.yml`. If none of its
    own is fast, golangci-lint fails with "no linters enabled".
  - This is the file that worked. GoLand took the change while it was open:

    ```xml
    <?xml version="1.0" encoding="UTF-8"?>
    <project version="4">
      <component name="GoLinterFmtOnSave">
        <option name="enabledOnSave" value="true" />
      </component>
      <component name="GoLinterSettings">
        <option name="customConfigFile" value="$PROJECT_DIR$/.config/jig/golangci.yml" />
        <option name="useCustomConfigFile" value="true" />
      </component>
    </project>
    ```

  - The plugin's setting "Only fast linters" is the property `fastOnly` in its code. The file lacks it while it has its
    default, which is true. GoLand's own serializer writes it as `<option name="fastOnly" value="false" />`, and reads
    that back.
  - The plugin's inspection `GoLinter` is off by default. By its code, the plugin turns it on itself only where it finds
    a `.golangci.yml` or the like in the project or above it, which `jig init` does not write.
  - All linters take 0.6 seconds on `internal/setup` with an empty cache, and the fast ones 0.1.
- Do not touch `internal/order`. The developer is trying another order there, in the main checkout.
- Change nothing in GoLand's own settings under `~/Library`, and nothing in another repository.
- Ask before you change anything else. File what else you find wrong with `/kiln:bug`.
