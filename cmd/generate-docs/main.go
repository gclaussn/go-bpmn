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

const (
	targetDir = "./src/reference"
)

func main() {
	if err := os.MkdirAll(targetDir, 0700); err != nil {
		log.Fatalf("failed to create reference directory: %v", err)
	}

	// go-bpmn
	gCli := generator{newRootCmd: func() *cobra.Command {
		return cli.New("").RootCmd()
	}}

	gCli.generateDocs("go-bpmn")
}

type generator struct {
	newRootCmd func() *cobra.Command
}

func (g generator) generateDocs(name string) {
	mdFileName := targetDir + "/" + name + ".md"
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
	b.WriteString("---\n")

	g.generateCommandDocs(b, rootCmd, nil)

	if _, err := mdFile.WriteString(b.String()); err != nil {
		log.Fatalf("failed to write md file %s: %v", mdFileName, err)
	}

	defer mdFile.Close()
}

func (g generator) generateCommandDocs(b *bytes.Buffer, cmd *cobra.Command, tree []string) {
	if cmd.Hidden {
		return
	}

	b.WriteRune('\n')
	b.WriteString(strings.Repeat("#", len(tree)+1))
	b.WriteRune(' ')

	if len(tree) == 0 {
		b.WriteString(cmd.Use)
	} else {
		b.WriteString(strings.Join(tree, "-"))
	}

	b.WriteRune('\n')

	helpTree := slices.Clone(tree)

	rootCmd := g.newRootCmd()
	rootCmd.SetArgs(append(helpTree, "-h"))
	rootCmd.SetOut(b)

	b.WriteString("```\n")

	if err := rootCmd.Execute(); err != nil {
		log.Fatalf("failed to execute help for %v: %v", helpTree, err)
	}

	b.WriteString("```\n")

	for _, child := range cmd.Commands() {
		childTree := slices.Clone(tree)
		g.generateCommandDocs(b, child, append(childTree, child.Use))
	}
}
