package conformance

import (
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
		"github.com/AviaryDevs/solovey-host/coreruntime":                      true,
		"github.com/AviaryDevs/solovey-host/coreruntime/inboundcontrol":       true,
		"github.com/AviaryDevs/solovey-host/componenthost":                    true,
		"github.com/AviaryDevs/solovey-host/componenthost/deploymentidentity": true,
		"github.com/AviaryDevs/solovey-host/componenthost/hostsurface":        true,
		"github.com/AviaryDevs/solovey-host/componenthost/managementevidence": true,
		"github.com/AviaryDevs/solovey-host/componenthost/resources":          true,
		"github.com/AviaryDevs/solovey-host/networkidentity":                  true,
		"github.com/AviaryDevs/solovey-host/network/intent":                   true,
		"github.com/AviaryDevs/solovey-host/network/planning":                 true,
		"github.com/AviaryDevs/solovey-host/hostref":                          true,
		"github.com/AviaryDevs/solovey-host/auditrecord":                      true,
		"github.com/AviaryDevs/solovey-host/observation":                      true,
		"github.com/AviaryDevs/solovey-host/operationref":                     true,
		"github.com/AviaryDevs/solovey-host/secretref":                        true,
		"github.com/AviaryDevs/solovey-host/scheduler":                        true,
		"github.com/AviaryDevs/solovey-host/resourcepressure":                 true,
		"github.com/AviaryDevs/solovey-host/componenthost/manifest":           true,
		"github.com/AviaryDevs/solovey-host/subscriptions/canonical":          true,
		"github.com/AviaryDevs/solovey-host/subscriptions/parseport":          true,
	}[dependency]
	sharedExecutionFixture := dependency == "github.com/AviaryDevs/solovey-platform/capability" ||
		dependency == "github.com/AviaryDevs/solovey-platform/brokerstate" ||
		dependency == "github.com/AviaryDevs/solovey-platform/containerfacts" ||
		dependency == "github.com/AviaryDevs/solovey-platform/mountevidence" ||
		dependency == "github.com/AviaryDevs/solovey-platform/memoryevidence" ||
		dependency == "github.com/AviaryDevs/solovey-platform/network/localevidence" ||
		dependency == "github.com/AviaryDevs/solovey-runtime/config/baseconfig" ||
		dependency == "github.com/AviaryDevs/solovey-runtime/config/candidate" ||
		dependency == "github.com/AviaryDevs/solovey-runtime/config/entityprojection" ||
		dependency == "github.com/AviaryDevs/solovey-runtime/config/protocol" ||
		dependency == "github.com/AviaryDevs/solovey-runtime/config/rules" ||
		dependency == "github.com/AviaryDevs/solovey-runtime/config/semanticjson" ||
		dependency == "github.com/AviaryDevs/solovey-runtime/config/tagrefs" ||
		dependency == "github.com/AviaryDevs/solovey-runtime/core/configcheck" ||
		dependency == "github.com/AviaryDevs/solovey-runtime/core/entityapply" ||
		dependency == "github.com/AviaryDevs/solovey-runtime/core/failover" ||
		dependency == "github.com/AviaryDevs/solovey-runtime/core/inboundmutation" ||
		dependency == "github.com/AviaryDevs/solovey-runtime/core/inboundshape" ||
		dependency == "github.com/AviaryDevs/solovey-runtime/core/resourceinventory" ||
		dependency == "github.com/AviaryDevs/solovey-runtime/core/restart" ||
		dependency == "github.com/AviaryDevs/solovey-runtime/core/runtime" ||
		dependency == "github.com/AviaryDevs/solovey-runtime/core/transportshape" ||
		dependency == "github.com/AviaryDevs/solovey-runtime/network/planner" ||
		dependency == "github.com/AviaryDevs/solovey-runtime/subscriptions/external" ||
		dependency == "github.com/AviaryDevs/solovey-runtime/subscriptions/parser"
	componentFixture := dependency == "github.com/AviaryDevs/solovey-component-observability-extra" || dependency == "github.com/robfig/cron/v3"
	if dependency != publicContractImport && !publicHost && !componentFixture && !sharedExecutionFixture && strings.Contains(strings.Split(dependency, "/")[0], ".") {
		return true
	}
	return dependency == "net" || (strings.HasPrefix(dependency, "net/") && dependency != "net/netip") || dependency == "os/exec" ||
		dependency == "database/sql" || dependency == "syscall" || dependency == "plugin"
}

func forbiddenImportInSource(name, dependency string) bool {
	// Only this test drives the shared HTTP transports against local fixtures.
	if filepath.ToSlash(filepath.Clean(name)) == "../conformance/shared_compatibility_test.go" {
		switch dependency {
		case "net", "net/http", "net/http/httptest":
			return false
		}
	}
	return forbiddenProofImport(dependency)
}

func TestDependencyRatchetRejectsPrivateAndExecutionImports(t *testing.T) {
	// Construct negative fixtures separately from the real source references.
	owner := "github.com/AviaryDevs/"
	for _, dependency := range []string{
		"github.com/AviaryDevs/solovey-ui/internal/secrets",
		"github.com/AviaryDevs/solovey-ui/service",
		"github.com/AviaryDevs/solovey-ui/database",
		"github.com/AviaryDevs/solovey-backend/storage/model",
		owner + "solovey-frontend",
		"github.com/AviaryDevs/solovey-contracts/internal/private",
		"github.com/AviaryDevs/solovey-host/internal/private",
		"github.com/AviaryDevs/solovey-host/componentkit/telegram",
		"github.com/AviaryDevs/solovey-component-observability-extra/internal/private",
		owner + "solovey-component-remote-outbound-subscriptions",
		"github.com/AviaryDevs/solovey-platform/internal/private",
		"github.com/AviaryDevs/solovey-runtime/internal/private",
		"example.invalid/other-module", "net", "net/http", "os/exec", "database/sql", "syscall", "plugin",
	} {
		t.Run(dependency, func(t *testing.T) {
			if !forbiddenProofImport(dependency) {
				t.Fatalf("private/production dependency accepted: %s", dependency)
			}
		})
	}
	for _, dependency := range []string{publicContractImport, "github.com/AviaryDevs/solovey-host/networkidentity", "github.com/AviaryDevs/solovey-host/hostref", "github.com/AviaryDevs/solovey-runtime/config/baseconfig", "net/netip", "encoding/json", "testing"} {
		if forbiddenProofImport(dependency) {
			t.Fatalf("public/stdlib proof dependency denied: %s", dependency)
		}
	}
	for _, dependency := range []string{"net", "net/http", "net/http/httptest"} {
		if forbiddenImportInSource("../conformance/shared_compatibility_test.go", dependency) ||
			!forbiddenImportInSource("../conformance/shared_compatibility.go", dependency) ||
			!forbiddenImportInSource("../conformance/other_test.go", dependency) {
			t.Fatalf("loopback test exception is not scoped: %s", dependency)
		}
	}
	if !forbiddenImportInSource("../conformance/shared_compatibility_test.go", "net/rpc") ||
		!forbiddenImportInSource("../conformance/shared_compatibility_test.go", owner+"solovey-backend/storage/model") {
		t.Fatal("loopback fixture gained unrelated transport or Panel authority")
	}
}

func TestNoPanelDependencyOrProductionEntryPoint(t *testing.T) {
	for _, name := range []string{"cmd", "daemon", "runtime", "database", "transport", "network", "installer", "frontend"} {
		if _, err := os.Stat("../" + name); !os.IsNotExist(err) {
			t.Fatalf("conformance harness gained production directory %s", name)
		}
	}
	err := filepath.WalkDir("..", func(name string, entry fs.DirEntry, walkErr error) error {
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
			if forbiddenImportInSource(name, dependency) {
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
