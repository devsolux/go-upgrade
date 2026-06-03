package module

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/Masterminds/semver/v3"
	"github.com/fatih/color"
)

func padRight(str string, length int) string {
	if len(str) >= length {
		return str
	}
	return str + strings.Repeat(" ", length-len(str))
}

type Module struct {
	Name string
	From *semver.Version
	To   *semver.Version
}

func (mod *Module) FormatName(length int) string {
	return mod.updateColor().SprintFunc()(padRight(mod.Name, length))
}

func (mod *Module) FormatFrom(length int) string {
	c := color.New(color.FgBlue).SprintFunc()
	return c(padRight(mod.From.String(), length))
}

func (mod *Module) FormatTo() string {
	green := color.New(color.FgGreen).SprintFunc()
	yellow := color.New(color.FgYellow).SprintFunc()
	red := color.New(color.FgRed).SprintFunc()
	var buf bytes.Buffer
	from := mod.From
	to := mod.To
	same := true
	fmt.Fprintf(&buf, "%d.", to.Major())
	if from.Minor() == to.Minor() {
		fmt.Fprintf(&buf, "%d.", to.Minor())
	} else {
		fmt.Fprintf(&buf, "%s%s", yellow(to.Minor()), yellow("."))
		same = false
	}
	if from.Patch() == to.Patch() || !same {
		fmt.Fprintf(&buf, "%d", to.Patch())
	} else {
		fmt.Fprintf(&buf, "%s", green(to.Patch()))
		same = false
	}
	if to.Prerelease() != "" {
		if from.Prerelease() == to.Prerelease() && same {
			fmt.Fprintf(&buf, "-%s", to.Prerelease())
		} else {
			fmt.Fprintf(&buf, "-%s", red(to.Prerelease()))
		}
	}
	if to.Metadata() != "" {
		fmt.Fprintf(&buf, "%s%s", green("+"), green(to.Metadata()))
	}
	return buf.String()
}

func (mod *Module) updateColor() *color.Color {
	from := mod.From
	to := mod.To
	switch {
	case to.Prerelease() != "":
		return color.New(color.FgRed)
	case from.Minor() < to.Minor():
		return color.New(color.FgYellow)
	case from.Patch() < to.Patch():
		return color.New(color.FgGreen)
	default:
		return color.New(color.FgWhite)
	}
}
