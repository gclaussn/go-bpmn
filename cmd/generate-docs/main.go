package main

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"slices"
	"strings"

	"github.com/gclaussn/go-bpmn/cli"
	"github.com/gclaussn/go-bpmn/daemon/pgd"
	"github.com/spf13/cobra"
)

func main() {
	// go-bpmn.md
	generator{newRootCmd: func() *cobra.Command {
		return cli.New("").RootCmd()
	}}.generate()

	// go-bpmn-pgd.md
	generator{newRootCmd: func() *cobra.Command {
		return pgd.New("").RootCmd()
	}}.generate()
}

type generator struct {
	newRootCmd func() *cobra.Command
}

func (g generator) generate() {
	rootCmd := g.newRootCmd()

	mdFileName := "./src/" + rootCmd.Use + ".md"
	mdFile, err := os.OpenFile(mdFileName, os.O_WRONLY|os.O_TRUNC|os.O_CREATE, 0700)
	if err != nil {
		log.Fatalf("failed to open md file %s: %v", mdFileName, err)
	}

	b := bytes.NewBufferString("")
	b.WriteString("---\n")
	b.WriteString("description: ")
	b.WriteString(rootCmd.Short)
	b.WriteRune('\n')
	b.WriteString("aside: false\n")
	b.WriteString("---\n")

	g.generateCommand(b, rootCmd, nil)

	if _, err := mdFile.WriteString(b.String()); err != nil {
		log.Fatalf("failed to write md file %s: %v", mdFileName, err)
	}

	defer mdFile.Close()
}

func (g generator) generateCommand(b *bytes.Buffer, cmd *cobra.Command, commandPath []string) {
	if cmd.Hidden {
		return
	}

	b.WriteRune('\n')
	b.WriteString(strings.Repeat("#", len(commandPath)+1))
	b.WriteRune(' ')

	if len(commandPath) == 0 {
		b.WriteString(cmd.Use)
	} else {
		b.WriteString(strings.Join(commandPath, " "))
	}

	b.WriteRune('\n')

	if len(commandPath) == 0 || !cmd.HasAvailableSubCommands() {
		rootCmd := g.newRootCmd()
		rootCmd.SetArgs(append(slices.Clone(commandPath), "-h"))
		rootCmd.SetOut(b)

		b.WriteRune('\n')
		b.WriteString("```\n")

		if err := rootCmd.Execute(); err != nil {
			log.Fatalf("failed to execute help for %v: %v", commandPath, err)
		}

		b.WriteRune('\n')
		b.WriteString("```\n")
	} else {
		b.WriteRune('\n')
		b.WriteString(cmd.Short)
		b.WriteRune('\n')
	}

	if includeOutput(cmd) {
		rootCmd := g.newRootCmd()
		rootCmd.SetArgs(commandPath)
		rootCmd.SetOut(b)

		b.WriteString("\nOutput:\n")
		b.WriteRune('\n')
		b.WriteString("```\n")

		if err := rootCmd.Execute(); err != nil {
			log.Fatalf("failed to execute help for %v: %v", commandPath, err)
		}

		b.WriteString("```\n")
	}

	if len(commandPath) != 0 {
		parentLink := strings.Join(commandPath[0:len(commandPath)-1], "-")

		b.WriteRune('\n')
		fmt.Fprintf(b, "[Parent](#%s)", parentLink)
		b.WriteRune('\n')
	}

	if cmd.HasAvailableSubCommands() {
		b.WriteRune('\n')
		b.WriteString("Commands:")
		b.WriteRune('\n')

		for _, subCommand := range cmd.Commands() {
			subCommandPath := slices.Clone(commandPath)
			subCommandPath = append(subCommandPath, subCommand.Use)
			subCommandLink := strings.Join(subCommandPath, "-")

			fmt.Fprintf(b, "- [%s](#%s)", subCommand.Use, subCommandLink)
			b.WriteRune('\n')
		}
	}

	for _, subCommand := range cmd.Commands() {
		subCommandPath := slices.Clone(commandPath)
		g.generateCommand(b, subCommand, append(subCommandPath, subCommand.Use))
	}
}

// includeOutput determines if the output of cmd should be included in the generated docs.
func includeOutput(cmd *cobra.Command) bool {
	switch cmd.Use {
	case "list-conf", "list-conf-opts":
		return true
	default:
		return false
	}
}
