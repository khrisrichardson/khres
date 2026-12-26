// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// takesContext reports whether binding c's flags needs a context: passing a
// file keeps its name, which only the engine knows.
func takesContext(c *command) bool {
	return slices.ContainsFunc(c.Flags, func(f flag) bool { return f.Kind == kindFile })
}

// goType returns the Go type of f's argument.
func goType(f *flag) string {
	var t string

	switch f.Kind {
	case kindBool:
		t = "bool"
	case kindInt:
		t = "int"
	case kindFile:
		t = "*dagger.File"
	case kindDirectory:
		t = "*dagger.Directory"
	case kindSecret:
		t = "*dagger.Secret"
	default:
		t = kindString
	}

	if f.Many && f.Kind == kindStrings {
		return "[]string"
	}

	if f.Many {
		return "[]" + t
	}

	return t
}

// parameters returns the parameter list of c's method: a context when it
// needs one, then one optional argument per flag, each documented with the
// flag's usage, so Dagger's CLI offers --<flag> as the tool does.
func parameters(c *command) string {
	if len(c.Flags) == 0 {
		return ""
	}

	var b strings.Builder

	b.WriteString("\n")

	if takesContext(c) {
		b.WriteString("\tctx context.Context,\n")
	}

	for i := range c.Flags {
		f := &c.Flags[i]

		// Before the usage: after one such as "Password", a secret scanner reads
		// what follows as the password.
		switch {
		case f.Kind == kindSecret && f.Env != "":
			fmt.Fprintf(&b, "\t// Set in %s, never on the command line.\n", f.Env)
		case f.Kind == kindSecret:
			b.WriteString("\t// Mounted as a file, whose path it takes.\n")
		}

		fmt.Fprintf(&b, "\t// --%s", f.Name)

		if f.Usage != "" {
			fmt.Fprintf(&b, ": %s", f.Usage)
		}

		b.WriteString("\n")

		if len(f.Values) > 0 {
			fmt.Fprintf(&b, "\t// One of: %s.\n", strings.Join(f.Values, ", "))
		}

		b.WriteString("\t// +optional\n")

		if f.Default != "" {
			fmt.Fprintf(&b, "\t// +default=%s\n", f.Default)
		}

		fmt.Fprintf(&b, "\t%s %s,\n", f.Param, goType(f))
	}

	return b.String()
}

// results returns what c's method returns: the command, and an error when
// passing a file can fail.
func results(typeName string, c *command) string {
	if takesContext(c) {
		return fmt.Sprintf("(*%sCommand, error)", typeName)
	}

	return "*" + typeName + "Command"
}

// passing returns the statements that pass each flag given to c's method to
// the command c, as --<flag>=<value>, or, for a file, directory or secret
// file, through WithFile, WithDirectory or WithSecretFile, which mount it. A
// secret the tool reads from an environment variable is set there through
// WithSecretVariable instead, and its flag is left off. A flag is passed only
// when its argument differs from the default the tool prints, so the tool's
// own default holds when it is left out.
func passing(c *command) string {
	var b strings.Builder

	for i := range c.Flags {
		f := &c.Flags[i]
		name := fmt.Sprintf("%q", "--"+f.Name)
		set := fmt.Sprintf("%q", "--"+f.Name+"=")

		switch {
		case f.Kind == kindFile:
			mounting(&b, f, "if %[1]s != nil {\nvar err error\n"+
				"if cmd, err = cmd.WithFile(ctx, %[2]s, %[1]s); err != nil {\nreturn nil, err\n}\n}\n")
		case f.Kind == kindDirectory:
			mounting(&b, f, "if %[1]s != nil {\ncmd = cmd.WithDirectory(%[2]s, %[1]s)\n}\n")
		case f.Kind == kindSecret && f.Env != "":
			fmt.Fprintf(&b, "if %[1]s != nil {\ncmd = cmd.WithSecretVariable(%[2]q, %[1]s)\n}\n",
				f.Param, f.Env)
		case f.Kind == kindSecret:
			mounting(&b, f, "if %[1]s != nil {\ncmd = cmd.WithSecretFile(%[2]s, %[1]s)\n}\n")
		case f.Many:
			fmt.Fprintf(&b, "for _, v := range %s {\ncmd = cmd.WithExec([]string{%s + v})\n}\n",
				f.Param, set)
		case f.Kind == kindBool && f.Default == printedTrue:
			fmt.Fprintf(&b, "if !%s {\ncmd = cmd.WithExec([]string{%q})\n}\n",
				f.Param, "--"+f.Name+"=false")
		case f.Kind == kindBool:
			fmt.Fprintf(&b, "if %s {\ncmd = cmd.WithExec([]string{%s})\n}\n", f.Param, name)
		case f.Kind == kindInt:
			fmt.Fprintf(&b, "if %s != %s {\ncmd = cmd.WithExec([]string{%s + strconv.Itoa(%s)})\n}\n",
				f.Param, orZero(f.Default, "0"), set, f.Param)
		default:
			fmt.Fprintf(&b, "if %s != %s {\ncmd = cmd.WithExec([]string{%s + %s})\n}\n",
				f.Param, orZero(f.Default, `""`), set, f.Param)
		}
	}

	return b.String()
}

// mounting writes to b the statement that passes f, a flag whose value is
// mounted, given as a format of the value, %[1]s, and the quoted flag, %[2]s;
// for a list, once per element.
func mounting(b *strings.Builder, f *flag, statement string) {
	value := f.Param
	if f.Many {
		value = "v"

		fmt.Fprintf(b, "for _, v := range %s {\n", f.Param)
	}

	fmt.Fprintf(b, statement, value, fmt.Sprintf("%q", "--"+f.Name))

	if f.Many {
		b.WriteString("}\n")
	}
}

// leaveOut moves the flags of c the bindings leave out from its flags to the
// names its documentation gives.
func leaveOut(c *command) {
	kept := make([]flag, 0, len(c.Flags))

	for i := range c.Flags {
		if c.Flags[i].LeftOut {
			c.LeftOut = append(c.LeftOut, "--"+c.Flags[i].Name)
		} else {
			kept = append(kept, c.Flags[i])
		}
	}

	c.Flags = kept
}

// orZero returns value, or zero when value is "".
func orZero(value, zero string) string {
	if value == "" {
		return zero
	}

	return value
}

// imports returns the packages the bindings of cmds use, given module, the
// Dagger module's name, which its generated dagger package is under.
func imports(module string, cmds []command) ([]string, error) {
	var ctx, number, objects bool

	for _, c := range cmds {
		for i := range c.Flags {
			f := &c.Flags[i]
			// Neither a mounted secret nor one set in a variable needs a context:
			// only a file keeps its name.
			ctx = ctx || f.Kind == kindFile
			number = number || (f.Kind == kindInt && !f.Many)
			objects = objects || f.Kind == kindFile || f.Kind == kindDirectory ||
				f.Kind == kindSecret
		}
	}

	var pkgs []string

	if ctx {
		pkgs = append(pkgs, `"context"`)
	}

	if number {
		pkgs = append(pkgs, `"strconv"`)
	}

	if objects {
		if module == "" {
			return nil, errors.New("a flag takes a file, directory or secret, so the bindings " +
				"import dagger/<module>/internal/dagger, and no module name was given")
		}

		pkgs = append(pkgs, "", fmt.Sprintf("%q", "dagger/"+module+"/internal/dagger"))
	}

	return pkgs, nil
}
