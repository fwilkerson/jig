package setup

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strings"
)

const (
	// golandConfig is where GoLand keeps how it runs golangci-lint in one project.
	golandConfig = ".idea/golinter.xml"

	// golandFile is a golandConfig without any setting.
	golandFile = "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<project version=\"4\">\n</project>"

	// golandJigConfig is how GoLand names jig's config.
	golandJigConfig = "$PROJECT_DIR$/" + golangciConfig
)

var (
	// golandSettings matches the settings that say how golangci-lint runs. The group is what they hold.
	golandSettings = regexp.MustCompile(`(?s)<component name="GoLinterSettings"\s*(?:/>|>(.*?)</component>)`)

	// golandReplaced matches each setting that golandWithJig sets.
	golandReplaced = regexp.MustCompile(
		`\s*<option name="(?:customConfigFile|fastOnly|useCustomConfigFile)"(?: value="[^"]*")?\s*/>`)
)

// setUpGoLand has GoLand show what jig's linters find, if the project has a directory .idea and GoLand does not use
// jig's config yet. It returns the file it wrote, if any, and what is left to do if it could not.
func (p project) setUpGoLand() (wrote, todo []string) {
	if info, err := os.Stat(p.path(".idea")); err != nil || !info.IsDir() {
		return nil, nil
	}

	usesJig, err := p.writeGoLand()
	if err != nil {
		return nil, []string{fmt.Sprintf("GoLand may not show what jig's linters find, since jig cannot change "+
			"%s: %v. In GoLand, under Settings | Go | Linters, set Use config to %s, and turn off Only fast linters.",
			golandConfig, err, golangciConfig)}
	}

	if usesJig {
		return nil, nil
	}

	return []string{golandConfig}, nil
}

// writeGoLand writes golandConfig, unless GoLand used jig's config already.
func (p project) writeGoLand() (usedJig bool, err error) {
	text, err := os.ReadFile(p.path(golandConfig))
	if errors.Is(err, fs.ErrNotExist) {
		text, err = []byte(golandFile), nil
	}

	if err != nil {
		return false, err
	}

	if usedJig, err = golandUsesJig(string(text)); usedJig || err != nil {
		return usedJig, err
	}

	changed := golandWithJig(string(text))
	if usesJig, err := golandUsesJig(changed); !usesJig || err != nil {
		return false, errors.New("it is not laid out as GoLand writes it")
	}

	return false, os.WriteFile(p.path(golandConfig), []byte(changed), 0o644)
}

// golandUsesJig reports whether text, the content of golandConfig, has GoLand run golangci-lint with jig's config.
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
	if err := xml.Unmarshal([]byte(text), &file); err != nil {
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

// golandWithJig returns text, the content of golandConfig, with jig's config and all linters chosen, and the rest as it
// was.
func golandWithJig(text string) string {
	const end = "</project>"

	before, after, _ := strings.Cut(text, end)
	before, after = strings.TrimSpace(before)+"\n  ", "\n"+end+after
	kept := ""

	if found := golandSettings.FindStringSubmatchIndex(text); found != nil {
		before, after = text[:found[0]], text[found[1]:]

		if found[2] >= 0 {
			kept = strings.TrimSpace(golandReplaced.ReplaceAllString(text[found[2]:found[3]], ""))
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
