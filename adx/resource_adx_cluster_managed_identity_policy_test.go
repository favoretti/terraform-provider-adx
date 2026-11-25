package adx

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/Azure/azure-kusto-go/kusto"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

func TestMergeManagedIdentityEntries(t *testing.T) {
	current := []managedIdentityPolicyEntry{
		{ObjectId: "11111111-1111-1111-1111-111111111111", IsSystem: true, AllowedUsages: "ExternalTable"},
		{ObjectId: "22222222-2222-2222-2222-222222222222", AllowedUsages: "All"},
	}
	sys := "system"
	user := "22222222-2222-2222-2222-222222222222"

	got := mergeManagedIdentityEntries(current, sys, &managedIdentityPolicyEntry{ObjectId: sys, AllowedUsages: "AutomatedFlows, ExternalTable"})
	want := []managedIdentityPolicyEntry{
		{ObjectId: user, AllowedUsages: "All"},
		{ObjectId: sys, AllowedUsages: "AutomatedFlows, ExternalTable"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("upsert system: got %+v, want %+v", got, want)
	}

	got = mergeManagedIdentityEntries(current, user, nil)
	want = []managedIdentityPolicyEntry{{ObjectId: sys, AllowedUsages: "ExternalTable"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("remove user: got %+v, want %+v", got, want)
	}

	if got = mergeManagedIdentityEntries(current[:1], sys, nil); len(got) != 0 {
		t.Fatalf("remove last: got %+v, want empty", got)
	}
}

func TestKeepUsageSpelling(t *testing.T) {
	got := keepUsageSpelling([]string{"All", "ExternalTable", "AutomatedFlows"}, []interface{}{"all", "externaltable", "NativeIngestion"})
	want := []string{"all", "externaltable", "AutomatedFlows"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// The acceptance test can't tell an in-place update from destroy+create; a replace would drop the entry in between.
func TestClusterManagedIdentityPolicyDatabaseNameNotForceNew(t *testing.T) {
	if resourceADXClusterManagedIdentityPolicy().Schema["database_name"].ForceNew {
		t.Fatal("database_name must not be ForceNew")
	}
}

func TestValidateAllUsageAlone(t *testing.T) {
	for _, tc := range []struct {
		usages  []interface{}
		wantErr bool
	}{
		{[]interface{}{"All"}, false},
		{[]interface{}{"ExternalTable", "AutomatedFlows"}, false},
		{[]interface{}{"all", "ExternalTable"}, true},
	} {
		if err := validateAllUsageAlone(tc.usages); (err != nil) != tc.wantErr {
			t.Errorf("%v: got error %v, want error %v", tc.usages, err, tc.wantErr)
		}
	}
}

func TestClusterManagedIdentityPolicyAllowedUsagesValidation(t *testing.T) {
	for usage, wantErr := range map[string]bool{"ExternalTable": false, "all": false, "": true, "ExternalTable,AutomatedFlows": true, "External Table": true} {
		diags := resourceADXClusterManagedIdentityPolicy().Validate(terraform.NewResourceConfigRaw(map[string]interface{}{
			"database_name": "db", "object_id": "system", "allowed_usages": []interface{}{usage},
		}))
		if diags.HasError() != wantErr {
			t.Errorf("allowed_usages %q: got error %v, want error %v (%v)", usage, diags.HasError(), wantErr, diags)
		}
	}
}

// The acceptance tests take over and finally delete the cluster's managed identity policy entries they touch:
// run them only against a dedicated test cluster, never a shared one.
func TestAccADXClusterManagedIdentityPolicy_basic(t *testing.T) {
	databaseName := testAccDatabaseName()
	resourceName := "adx_cluster_managed_identity_policy.test"

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAccPreCheck(t) },
		Providers:    testAccProviders,
		CheckDestroy: testAccCheckManagedIdentityEntryInADX(databaseName, "system", ""),
		Steps: []resource.TestStep{
			{
				Config: testAccADXClusterManagedIdentityPolicyConfig(databaseName, `["ExternalTable"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "object_id", "system"),
					resource.TestCheckResourceAttr(resourceName, "allowed_usages.#", "1"),
				),
			},
			{
				Config: testAccADXClusterManagedIdentityPolicyConfig(databaseName, `["ExternalTable", "AutomatedFlows"]`),
				Check:  resource.TestCheckResourceAttr(resourceName, "allowed_usages.#", "2"),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				// ADX stores `All`; the framework fails this step if the plan after apply is not empty.
				Config: testAccADXClusterManagedIdentityPolicyConfig(databaseName, `["all"]`),
				Check:  testAccCheckManagedIdentityEntryInADX(databaseName, "system", "All"),
			},
		},
	})
}

// Two entries side by side: changing the user-assigned one must leave the system one untouched.
func TestAccADXClusterManagedIdentityPolicy_userAssigned(t *testing.T) {
	objectId := testAccManagedIdentityUAMI(t)
	databaseName := testAccDatabaseName()
	resourceName := "adx_cluster_managed_identity_policy.uami"

	resource.Test(t, resource.TestCase{
		PreCheck:  func() { testAccPreCheck(t) },
		Providers: testAccProviders,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccCheckManagedIdentityEntryInADX(databaseName, "system", ""),
			testAccCheckManagedIdentityEntryInADX(databaseName, objectId, ""),
		),
		Steps: []resource.TestStep{
			{
				Config: testAccADXClusterManagedIdentityPolicyUserAssignedConfig(databaseName, objectId, `["NativeIngestion"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "object_id", objectId),
					resource.TestCheckResourceAttr(resourceName, "allowed_usages.#", "1"),
					resource.TestCheckResourceAttr("adx_cluster_managed_identity_policy.test", "allowed_usages.#", "1"),
				),
			},
			{
				Config: testAccADXClusterManagedIdentityPolicyUserAssignedConfig(databaseName, objectId, `["NativeIngestion", "AutomatedFlows"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "allowed_usages.#", "2"),
					resource.TestCheckResourceAttr("adx_cluster_managed_identity_policy.test", "allowed_usages.#", "1"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccADXClusterManagedIdentityPolicyUserAssignedConfig(databaseName string, objectId string, usages string) string {
	return testAccADXClusterManagedIdentityPolicyConfig(databaseName, `["ExternalTable"]`) +
		testAccManagedIdentityResource("uami", databaseName, objectId, usages)
}

// Requires the test cluster to have a system-assigned managed identity.
func testAccADXClusterManagedIdentityPolicyConfig(databaseName string, usages string) string {
	return testAccManagedIdentityResource("test", databaseName, "system", usages)
}

// Entries created before Terraform touches the policy: the foreign one must survive every change, the one for
// the managed identity is taken over and overwritten.
func TestAccADXClusterManagedIdentityPolicy_foreignEntries(t *testing.T) {
	uami := testAccManagedIdentityUAMI(t)
	databaseName := testAccDatabaseName()
	t.Cleanup(func() { testAccSetManagedIdentityEntry(t, databaseName, uami, "") })

	resource.Test(t, resource.TestCase{
		PreCheck:  func() { testAccPreCheck(t) },
		Providers: testAccProviders,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccCheckManagedIdentityEntryInADX(databaseName, "system", ""),
			testAccCheckManagedIdentityEntryInADX(databaseName, uami, "NativeIngestion"),
		),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					testAccSetManagedIdentityEntry(t, databaseName, uami, "NativeIngestion")
					testAccSetManagedIdentityEntry(t, databaseName, "system", "SandboxArtifacts")
				},
				Config: testAccADXClusterManagedIdentityPolicyConfig(databaseName, `["ExternalTable"]`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckManagedIdentityEntryInADX(databaseName, "system", "ExternalTable"),
					testAccCheckManagedIdentityEntryInADX(databaseName, uami, "NativeIngestion"),
				),
			},
			{
				Config: testAccADXClusterManagedIdentityPolicyConfig(databaseName, `["ExternalTable", "AutomatedFlows"]`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckManagedIdentityEntryInADX(databaseName, "system", "AutomatedFlows, ExternalTable"),
					testAccCheckManagedIdentityEntryInADX(databaseName, uami, "NativeIngestion"),
				),
			},
		},
	})
}

// Changes made outside Terraform (entry deleted, usages changed) are detected and reverted on the next apply.
func TestAccADXClusterManagedIdentityPolicy_drift(t *testing.T) {
	databaseName := testAccDatabaseName()
	config := testAccADXClusterManagedIdentityPolicyConfig(databaseName, `["ExternalTable"]`)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAccPreCheck(t) },
		Providers:    testAccProviders,
		CheckDestroy: testAccCheckManagedIdentityEntryInADX(databaseName, "system", ""),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check:  testAccCheckManagedIdentityEntryInADX(databaseName, "system", "ExternalTable"),
			},
			{
				PreConfig: func() { testAccSetManagedIdentityEntry(t, databaseName, "system", "") },
				Config:    config,
				Check:     testAccCheckManagedIdentityEntryInADX(databaseName, "system", "ExternalTable"),
			},
			{
				PreConfig: func() { testAccSetManagedIdentityEntry(t, databaseName, "system", "SandboxArtifacts") },
				Config:    config,
				Check:     testAccCheckManagedIdentityEntryInADX(databaseName, "system", "ExternalTable"),
			},
		},
	})
}

// object_id is ForceNew (old entry gone, new one present); database_name is only the command context and updates in place.
func TestAccADXClusterManagedIdentityPolicy_changeIdentityAndDatabase(t *testing.T) {
	uami := testAccManagedIdentityUAMI(t)
	secondDatabase := os.Getenv("ADX_TEST_SECOND_DATABASE")
	if secondDatabase == "" {
		t.Skip("ADX_TEST_SECOND_DATABASE must be set to a second database on the test cluster")
	}
	databaseName := testAccDatabaseName()
	resourceName := "adx_cluster_managed_identity_policy.test"

	resource.Test(t, resource.TestCase{
		PreCheck:  func() { testAccPreCheck(t) },
		Providers: testAccProviders,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccCheckManagedIdentityEntryInADX(databaseName, "system", ""),
			testAccCheckManagedIdentityEntryInADX(databaseName, uami, ""),
		),
		Steps: []resource.TestStep{
			{
				Config: testAccManagedIdentityResource("test", databaseName, "system", `["ExternalTable"]`),
				Check:  testAccCheckManagedIdentityEntryInADX(databaseName, "system", "ExternalTable"),
			},
			{
				Config: testAccManagedIdentityResource("test", databaseName, uami, `["ExternalTable"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "object_id", uami),
					testAccCheckManagedIdentityEntryInADX(databaseName, "system", ""),
					testAccCheckManagedIdentityEntryInADX(databaseName, uami, "ExternalTable"),
				),
			},
			{
				Config: testAccManagedIdentityResource("test", secondDatabase, uami, `["ExternalTable"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "database_name", secondDatabase),
					resource.TestMatchResourceAttr(resourceName, "id", regexp.MustCompile(`\|`+regexp.QuoteMeta(secondDatabase)+`\|`)),
					testAccCheckManagedIdentityEntryInADX(secondDatabase, uami, "ExternalTable"),
				),
			},
		},
	})
}

func TestAccADXClusterManagedIdentityPolicy_invalid(t *testing.T) {
	databaseName := testAccDatabaseName()
	notOnCluster := "00000000-0000-0000-0000-000000000001"

	resource.Test(t, resource.TestCase{
		PreCheck:  func() { testAccPreCheck(t) },
		Providers: testAccProviders,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccCheckManagedIdentityEntryInADX(databaseName, "system", ""),
			testAccCheckManagedIdentityEntryInADX(databaseName, notOnCluster, ""),
		),
		Steps: []resource.TestStep{
			{
				Config:      testAccManagedIdentityResource("test", databaseName, "not-a-uuid", `["ExternalTable"]`),
				ExpectError: regexp.MustCompile(`expected the value "system" or a valid UUID`),
			},
			{
				Config:      testAccManagedIdentityResource("test", databaseName, notOnCluster, `["ExternalTable"]`),
				ExpectError: regexp.MustCompile(`verify the managed identity is assigned to your cluster`),
			},
			{
				Config:      testAccManagedIdentityResource("test", databaseName, "system", `["NoSuchUsage"]`),
				ExpectError: regexp.MustCompile(`Invalid json object provided for ManagedIdentityPolicy`),
			},
		},
	})
}

func testAccManagedIdentityResource(name string, databaseName string, objectId string, usages string) string {
	return fmt.Sprintf(`
	resource "adx_cluster_managed_identity_policy" "%s" {
		database_name  = "%s"
		object_id      = "%s"
		allowed_usages = %s
	}
	`, name, databaseName, objectId, usages)
}

func testAccManagedIdentityUAMI(t *testing.T) string {
	v := os.Getenv("ADX_TEST_UAMI_OBJECT_ID")
	if v == "" {
		t.Skip("ADX_TEST_UAMI_OBJECT_ID must be set to the principal ID of a user-assigned identity assigned to the test cluster")
	}
	return v
}

// PreConfig runs before Terraform configures the provider, so testAccProvider.Meta() can still be nil there.
var testAccManagedIdentityMeta = &Meta{KustoClientsMap: map[string]*kusto.Client{}}

// testAccSetManagedIdentityEntry changes the policy outside Terraform; empty usages removes the entry.
func testAccSetManagedIdentityEntry(t *testing.T, databaseName string, objectId string, usages string) {
	t.Helper()
	var entry *managedIdentityPolicyEntry
	if usages != "" {
		entry = &managedIdentityPolicyEntry{ObjectId: objectId, AllowedUsages: usages}
	}
	if err := updateClusterManagedIdentityPolicy(context.Background(), testAccManagedIdentityMeta, GetTestClusterConfig(), databaseName, objectId, entry); err != nil {
		t.Fatalf("setting managed identity policy entry for %s outside Terraform: %+v", objectId, err)
	}
}

// testAccCheckManagedIdentityEntryInADX checks the entry as ADX stores it; empty usages means it must not exist.
func testAccCheckManagedIdentityEntryInADX(databaseName string, objectId string, usages string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		entries, err := readClusterManagedIdentityPolicy(context.Background(), testAccManagedIdentityMeta, GetTestClusterConfig(), databaseName)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if !e.matches(objectId) {
				continue
			}
			if usages == "" {
				return fmt.Errorf("managed identity policy entry for %s still exists", objectId)
			}
			if got, want := normalizeUsages(e.AllowedUsages), normalizeUsages(usages); got != want {
				return fmt.Errorf("managed identity policy entry for %s: got AllowedUsages %q, want %q", objectId, got, want)
			}
			return nil
		}
		if usages != "" {
			return fmt.Errorf("managed identity policy entry for %s not found", objectId)
		}
		return nil
	}
}

func normalizeUsages(s string) string {
	var usages []string
	for _, u := range strings.Split(s, ",") {
		if u = strings.TrimSpace(u); u != "" {
			usages = append(usages, u)
		}
	}
	sort.Strings(usages)
	return strings.Join(usages, ", ")
}
