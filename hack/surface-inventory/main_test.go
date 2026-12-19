package main

import (
	"bytes"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func fixtureTree() *cobra.Command {
	root := &cobra.Command{Use: "tool", Annotations: map[string]string{cobra.CommandDisplayNameAnnotation: "kubectl kmoot"}}
	root.PersistentFlags().String("context", "", "")
	get := &cobra.Command{Use: "get", Run: func(*cobra.Command, []string) {}}
	crews := &cobra.Command{Use: "crews", Run: func(*cobra.Command, []string) {}}
	crews.Flags().StringP("output", "o", "", "")
	crews.Flags().Bool("all", false, "")
	get.AddCommand(crews)
	root.AddCommand(get, &cobra.Command{Use: "help"}, &cobra.Command{Use: "completion"})
	return root
}

func TestLinesWalkAndFormat(t *testing.T) {
	want := []string{
		"command\tkmoot",
		"command\tkmoot get",
		"command\tkmoot get crews",
		"flag\tkmoot\t--context",
		"flag\tkmoot get crews\t--all",
		"flag\tkmoot get crews\t--output",
	}
	if got := Lines(fixtureTree()); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestLinesListsAPersistentFlagOnlyWhereItIsDefined(t *testing.T) {
	for _, line := range Lines(fixtureTree()) {
		if line == "flag\tkmoot get\t--context" || line == "flag\tkmoot get crews\t--context" {
			t.Fatalf("inherited flag listed again: %q", line)
		}
	}
}

func TestLinesSkipsCobraAutoCommands(t *testing.T) {
	for _, line := range Lines(fixtureTree()) {
		if line == "command\tkmoot help" || line == "command\tkmoot completion" {
			t.Fatalf("auto command listed: %q", line)
		}
	}
}

func TestLinesOfALoneRoot(t *testing.T) {
	got := Lines(&cobra.Command{Use: "anything"})
	if want := []string{"command\tkmoot"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestWriteOneLinePerEntry(t *testing.T) {
	var out bytes.Buffer
	if err := write(&out, fixtureTree()); err != nil {
		t.Fatal(err)
	}
	if got := bytes.Count(out.Bytes(), []byte("\n")); got != 6 {
		t.Fatalf("got %d lines, want 6", got)
	}
}

func TestWriteReportsAWriterError(t *testing.T) {
	if err := write(failingWriter{}, fixtureTree()); err == nil {
		t.Fatal("want an error from a failing writer")
	}
}

func TestTheRealTreeIsInventoried(t *testing.T) {
	got := Lines(realRoot())
	if len(got) < 10 {
		t.Fatalf("the kmoot tree has only %d inventory lines", len(got))
	}
	for _, line := range got {
		if strings.Contains(line, "kmoot kmoot") || strings.Contains(line, "kubectl") {
			t.Fatalf("the root is named twice or by its display name: %q", line)
		}
	}
}

func TestCommittedInventoryMatchesTheTree(t *testing.T) {
	var out bytes.Buffer
	if err := write(&out, realRoot()); err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("../../architecture/surface/inventory.txt")
	if err != nil {
		t.Fatal(err)
	}
	if out.String() != string(want) {
		t.Fatal("architecture/surface/inventory.txt is stale; run: go run ./hack/surface-inventory > architecture/surface/inventory.txt")
	}
}
