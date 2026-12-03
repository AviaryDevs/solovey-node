package conformance

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const publicContractImport = "github.com/AviaryDevs/solovey-contracts/management/v1"

func forbiddenProofImport(dependency string) bool {
	publicHost := map[string]bool{
		"github.com/AviaryDevs/solovey-host/coreruntime":            true,
		"github.com/AviaryDevs/solovey-host/componenthost":          true,
		"github.com/AviaryDevs/solovey-host/networkidentity":        true,
		"github.com/AviaryDevs/solovey-host/hostref":                true,
		"github.com/AviaryDevs/solovey-host/auditrecord":            true,
		"github.com/AviaryDevs/solovey-host/observation":            true,
		"github.com/AviaryDevs/solovey-host/operationref":           true,
		"github.com/AviaryDevs/solovey-host/secretref":              true,
		"github.com/AviaryDevs/solovey-host/scheduler":              true,
		"github.com/AviaryDevs/solovey-host/componenthost/manifest": true,
	}[dependency]
	componentFixture := dependency == "github.com/AviaryDevs/solovey-component-observability-extra" || dependency == "github.com/robfig/cron/v3"
	if dependency != publicContractImport && !publicHost && !componentFixture && strings.Contains(strings.Split(dependency, "/")[0], ".") {
		return true
	}
	return dependency == "net" || (strings.HasPrefix(dependency, "net/") && dependency != "net/netip") || dependency == "os/exec" ||
		dependency == "database/sql" || dependency == "syscall" || dependency == "plugin"
}

func TestDependencyRatchetRejectsPrivateAndExecutionImports(t *testing.T) {
	for _, dependency := range []string{
		"github.com/AviaryDevs/solovey-ui/internal/secrets",
		"github.com/AviaryDevs/solovey-ui/service",
		"github.com/AviaryDevs/solovey-ui/database",
		"github.com/AviaryDevs/solovey-contracts/internal/private",
		"github.com/AviaryDevs/solovey-host/internal/private",
		"github.com/AviaryDevs/solovey-host/componentkit/telegram",
		"github.com/AviaryDevs/solovey-component-observability-extra/internal/private",
		"example.invalid/other-module", "net", "net/http", "os/exec", "database/sql", "syscall", "plugin",
	} {
		t.Run(dependency, func(t *testing.T) {
			if !forbiddenProofImport(dependency) {
				t.Fatalf("private/production dependency accepted: %s", dependency)
			}
		})
	}
	for _, dependency := range []string{publicContractImport, "github.com/AviaryDevs/solovey-host/networkidentity", "github.com/AviaryDevs/solovey-host/hostref", "net/netip", "encoding/json", "testing"} {
		if forbiddenProofImport(dependency) {
			t.Fatalf("public/stdlib proof dependency denied: %s", dependency)
		}
	}
}

func TestNoPanelPrivateOrProductionRuntimeDependency(t *testing.T) {
	metadata, err := os.ReadFile("../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	pinJSON, err := os.ReadFile("../contracts/PIN.json")
	if err != nil {
		t.Fatal(err)
	}
	var pin struct{ Module, Version string }
	if err := json.Unmarshal(pinJSON, &pin); err != nil || pin.Module != "github.com/AviaryDevs/solovey-contracts" || pin.Version == "" {
		t.Fatal("missing accepted Contracts pin")
	}
	hostJSON, err := os.ReadFile("../host/PIN.json")
	if err != nil {
		t.Fatal(err)
	}
	var hostPin struct {
		Module, Version string
		Dependencies    map[string]string
	}
	if err := json.Unmarshal(hostJSON, &hostPin); err != nil || hostPin.Module != "github.com/AviaryDevs/solovey-host" || hostPin.Version == "" {
		t.Fatal("missing accepted Host pin")
	}
	if len(hostPin.Dependencies) != 1 || hostPin.Dependencies["github.com/robfig/cron/v3"] != "v3.0.1" {
		t.Fatal("unreviewed shared scheduler dependency")
	}
	componentJSON, err := os.ReadFile("../host/COMPONENT_PIN.json")
	if err != nil {
		t.Fatal(err)
	}
	var componentPin struct{ Module, Version string }
	if err := json.Unmarshal(componentJSON, &componentPin); err != nil || componentPin.Module != "github.com/AviaryDevs/solovey-component-observability-extra" || componentPin.Version != "v0.1.2" {
		t.Fatal("unapproved component fixture source")
	}
	expected := "module github.com/AviaryDevs/solovey-node\n\ngo 1.26.10\n\nrequire (\n\t" + componentPin.Module + " " + componentPin.Version + "\n\t" + pin.Module + " " + pin.Version + "\n\t" + hostPin.Module + " " + hostPin.Version + "\n\tgithub.com/robfig/cron/v3 v3.0.1\n)\n"
	if strings.ReplaceAll(string(metadata), "\r\n", "\n") != expected {
		t.Fatal("proof module gained unapproved dependency/toolchain/replace drift")
	}
	for _, name := range []string{"cmd", "daemon", "runtime", "database", "transport", "network", "installer", "frontend"} {
		if _, err := os.Stat("../" + name); !os.IsNotExist(err) {
			t.Fatalf("conformance harness gained production directory %s", name)
		}
	}
	err = filepath.WalkDir("..", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() && (entry.Name() == ".git" || entry.Name() == ".tmp") {
			return filepath.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(name, ".go") {
			return nil
		}
		source, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			return err
		}
		if source.Name.Name == "main" {
			t.Fatalf("conformance harness gained executable package: %s", name)
		}
		for _, imported := range source.Imports {
			dependency, err := strconv.Unquote(imported.Path.Value)
			if err != nil {
				return err
			}
			if forbiddenProofImport(dependency) {
				t.Fatalf("external/private/production coupling %s: %s", name, dependency)
			}
		}
		ast.Inspect(source, func(node ast.Node) bool {
			if declaration, ok := node.(*ast.FuncDecl); ok && declaration.Name.Name == "main" {
				t.Fatalf("conformance harness gained daemon entrypoint: %s", name)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
