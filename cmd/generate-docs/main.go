package main

import (
	"bytes"
	"log"
	"os"
	"slices"
	"strings"

	"github.com/gclaussn/go-bpmn/cli"
	"github.com/spf13/cobra"
)

func main() {
	goBpmn := generator{newRootCmd: func() *cobra.Command {
		return cli.New("").RootCmd()
	}}

	goBpmn.generate("go-bpmn")
}

type generator struct {
	newRootCmd func() *cobra.Command
}

func (g generator) generate(name string) {
	mdFileName := "./src/" + name + ".md"
	mdFile, err := os.OpenFile(mdFileName, os.O_WRONLY|os.O_TRUNC, 0700)
	if err != nil {
		log.Fatalf("failed to open md file %s: %v", mdFileName, err)
	}

	rootCmd := g.newRootCmd()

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

func (g generator) generateCommand(b *bytes.Buffer, cmd *cobra.Command, tree []string) {
	if cmd.Hidden {
		return
	}

	b.WriteRune('\n')
	b.WriteString(strings.Repeat("#", len(tree)+1))
	b.WriteRune(' ')

	if len(tree) == 0 {
		b.WriteString(cmd.Use)
	} else {
		b.WriteString(strings.Join(tree, " "))
	}

	b.WriteRune('\n')

	helpTree := slices.Clone(tree)

	rootCmd := g.newRootCmd()
	rootCmd.SetArgs(append(helpTree, "-h"))
	rootCmd.SetOut(b)

	b.WriteRune('\n')
	b.WriteString("```\n")

	if err := rootCmd.Execute(); err != nil {
		log.Fatalf("failed to execute help for %v: %v", helpTree, err)
	}

	b.WriteRune('\n')
	b.WriteString("```\n")

	for _, child := range cmd.Commands() {
		childTree := slices.Clone(tree)
		g.generateCommand(b, child, append(childTree, child.Use))
	}
}
