package setup

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	// golandSettings is where GoLand keeps how it runs golangci-lint in one project.
	golandSettings = ".idea/golinter.xml"

	// golandProfile is where GoLand keeps which of its inspections are on in one project.
	golandProfile = ".idea/inspectionProfiles/Project_Default.xml"

	// golandProfileChoice is where GoLand keeps which inspection profile a project uses. Without it, that is
	// golandProfile.
	golandProfileChoice = ".idea/inspectionProfiles/profiles_settings.xml"

	// golandJigConfig is how GoLand names jig's config.
	golandJigConfig = "$PROJECT_DIR$/" + golangciConfig
)

var (
	// golandLinter matches the settings that say how golangci-lint runs. The group is what they hold.
	golandLinter = regexp.MustCompile(`(?s)<component name="GoLinterSettings"\s*(?:/>|>(.*?)</component>)`)

	// golandJigOptions matches the options that jig sets itself: which config golangci-lint uses, and whether only
	// fast linters run.
	golandJigOptions = regexp.MustCompile(
		`\s*<option name="(?:customConfigFile|fastOnly|useCustomConfigFile)"(?: value="[^"]*")?\s*/>`)
)

// A golandFile is one that jig changes for GoLand to show what jig's linters find.
type golandFile struct {
	path   string
	empty  string                     // the file as GoLand would start it
	isSet  func(string) (bool, error) // whether a content needs no change by jig
	set    func(string) string        // the content with jig's change
	byHand string                     // what to do in GoLand if jig cannot change the file
}

// changeGoLand makes jig's change to a file, unless the file needs none.
func (p project) changeGoLand(f golandFile) (changed bool, err error) {
	text, err := os.ReadFile(p.path(f.path))
	if errors.Is(err, fs.ErrNotExist) {
		text, err = []byte(f.empty), nil
	}

	if err != nil {
		return false, err
	}

	if isSet, err := f.isSet(string(text)); isSet || err != nil {
		return false, err
	}

	set := f.set(string(text))
	if isSet, err := f.isSet(set); !isSet || err != nil {
		return false, errors.New("it is not laid out as GoLand writes it")
	}

	if err := os.MkdirAll(filepath.Dir(p.path(f.path)), 0o755); err != nil {
		return false, err
	}

	return true, os.WriteFile(p.path(f.path), []byte(set), 0o644)
}

// setUpGoLand has GoLand show what jig's linters find, if the project has a directory .idea. It returns the files it
// wrote, and what is left to do for those it could not change.
func (p project) setUpGoLand() (wrote, todo []string) {
	if info, err := os.Stat(p.path(".idea")); err != nil || !info.IsDir() {
		return nil, nil
	}

	goland := []golandFile{{
		path:  golandSettings,
		empty: "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<project version=\"4\">\n</project>",
		isSet: golandUsesJig,
		set:   golandWithJig,
		byHand: "under Settings | Go | Linters, set Use config to " + golangciConfig +
			", and turn off Only fast linters",
	}}

	if !p.usesOtherGoLandProfile() {
		goland = append(goland, golandFile{
			path: golandProfile,
			empty: "<component name=\"InspectionProjectProfileManager\">\n  <profile version=\"1.0\">\n" +
				"    <option name=\"myName\" value=\"Project Default\" />\n  </profile>\n</component>",
			isSet:  golandSaysWhetherToLint,
			set:    golandWithLintOn,
			byHand: "under Settings | Editor | Inspections, turn on Warnings from 'golangci-lint'",
		})
	}

	for _, f := range goland {
		changed, err := p.changeGoLand(f)
		if err != nil {
			todo = append(todo, fmt.Sprintf("GoLand may not show what jig's linters find, since jig cannot change "+
				"%s: %v. In GoLand, %s.", f.path, err, f.byHand))
		}

		if changed {
			wrote = append(wrote, f.path)
		}
	}

	return wrote, todo
}

// usesOtherGoLandProfile reports whether the developer has chosen another profile than golandProfile, such as one that
// all projects share. GoLand then ignores golandProfile.
func (p project) usesOtherGoLandProfile() bool {
	const name = `name="PROJECT_PROFILE"`

	return p.mentions(golandProfileChoice, `name="USE_PROJECT_PROFILE" value="false"`) ||
		p.mentions(golandProfileChoice, name) && !p.mentions(golandProfileChoice, name+` value="Project Default"`)
}

// decodeGoLand decodes text, the content of a file of GoLand's, into file. Unlike xml.Unmarshal, it fails if there is
// anything but the one element, such as what a merge left behind.
func decodeGoLand(text string, file any) error {
	decoder := xml.NewDecoder(strings.NewReader(text))
	depth, roots := 0, 0

	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return xml.Unmarshal([]byte(text), file)
		}

		if err != nil {
			return err
		}

		switch t := token.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
			}

			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(t)) > 0 {
				return fmt.Errorf("it has text outside of its XML: %q", bytes.TrimSpace(t))
			}
		}

		if roots > 1 {
			return errors.New("it holds more than one XML document")
		}
	}
}

// golandSaysWhetherToLint reports whether text, the content of golandProfile, says anything of golangci-lint, be it
// that it is on or that it is off.
func golandSaysWhetherToLint(text string) (bool, error) {
	var file struct {
		XMLName     xml.Name `xml:"component"`
		Inspections []struct {
			Class string `xml:"class,attr"`
		} `xml:"profile>inspection_tool"`
	}
	if err := decodeGoLand(text, &file); err != nil {
		return false, err
	}

	for _, i := range file.Inspections {
		if i.Class == "GoLinter" {
			return true, nil
		}
	}

	return false, nil
}

// golandUsesJig reports whether text, the content of golandSettings, has GoLand run golangci-lint with jig's config.
func golandUsesJig(text string) (bool, error) {
	var file struct {
		XMLName    xml.Name `xml:"project"`
		Components []struct {
			Name    string `xml:"name,attr"`
			Options []struct {
				Name  string `xml:"name,attr"`
				Value string `xml:"value,attr"`
			} `xml:"option"`
		} `xml:"component"`
	}
	if err := decodeGoLand(text, &file); err != nil {
		return false, err
	}

	options := map[string]string{}

	for _, c := range file.Components {
		if c.Name != "GoLinterSettings" {
			continue
		}

		for _, o := range c.Options {
			options[o.Name] = o.Value
		}
	}

	return options["customConfigFile"] == golandJigConfig && options["useCustomConfigFile"] == "true", nil
}

// golandWithJig returns text, the content of golandSettings, with jig's config and all linters chosen, and the rest as
// it was.
func golandWithJig(text string) string {
	const end = "</project>"

	before, after, _ := strings.Cut(text, end)
	before, after = strings.TrimSpace(before)+"\n  ", "\n"+end+after
	kept := ""

	if found := golandLinter.FindStringSubmatchIndex(text); found != nil {
		before, after = text[:found[0]], text[found[1]:]

		if found[2] >= 0 {
			kept = strings.TrimSpace(golandJigOptions.ReplaceAllString(text[found[2]:found[3]], ""))
		}
	}

	if kept != "" {
		kept = "\n    " + kept
	}

	return before + `<component name="GoLinterSettings">` + kept + `
    <option name="customConfigFile" value="` + golandJigConfig + `" />
    <option name="fastOnly" value="false" />
    <option name="useCustomConfigFile" value="true" />
  </component>` + after
}

// golandWithLintOn returns text, the content of golandProfile, with golangci-lint on.
func golandWithLintOn(text string) string {
	const end = "</profile>"

	before, after, _ := strings.Cut(text, end)

	return strings.TrimSpace(before) + "\n    " +
		`<inspection_tool class="GoLinter" enabled="true" level="WARNING" enabled_by_default="true" />` +
		"\n  " + end + after
}
