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

	got = mergeManagedIdentityEntries(current, strings.ToUpper(user), &managedIdentityPolicyEntry{ObjectId: user, AllowedUsages: "ExternalTable"})
	want = []managedIdentityPolicyEntry{{ObjectId: sys, AllowedUsages: "ExternalTable"}, {ObjectId: user, AllowedUsages: "ExternalTable"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("upsert user, object_id in other case: got %+v, want %+v", got, want)
	}

	other := "33333333-3333-3333-3333-333333333333"
	got = mergeManagedIdentityEntries(current, other, &managedIdentityPolicyEntry{ObjectId: other, AllowedUsages: "All"})
	want = []managedIdentityPolicyEntry{{ObjectId: sys, AllowedUsages: "ExternalTable"}, {ObjectId: user, AllowedUsages: "All"}, {ObjectId: other, AllowedUsages: "All"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("insert new identity: got %+v, want %+v", got, want)
	}
}

func TestManagedIdentityEntryMatches(t *testing.T) {
	sysEntry := managedIdentityPolicyEntry{ObjectId: "11111111-1111-1111-1111-111111111111", IsSystem: true}
	userEntry := managedIdentityPolicyEntry{ObjectId: "aaaaaaaa-1111-1111-1111-111111111111"}
	for _, tc := range []struct {
		entry    managedIdentityPolicyEntry
		objectId string
		want     bool
	}{
		{sysEntry, "system", true},
		{sysEntry, "SYSTEM", true},
		{userEntry, "system", false},
		{userEntry, "AAAAAAAA-1111-1111-1111-111111111111", true},
		{userEntry, "bbbbbbbb-1111-1111-1111-111111111111", false},
		// Pins current behavior: the system identity configured by its GUID matches the system entry and is written back
		// as that GUID instead of `system`. Not supported by the docs; how ADX handles it is untested.
		{sysEntry, "11111111-1111-1111-1111-111111111111", true},
	} {
		if got := tc.entry.matches(tc.objectId); got != tc.want {
			t.Errorf("%+v.matches(%q) = %v, want %v", tc.entry, tc.objectId, got, tc.want)
		}
	}
}

func TestKeepUsageSpelling(t *testing.T) {
	got := keepUsageSpelling([]string{"All", "ExternalTable", "AutomatedFlows"}, []interface{}{"all", "externaltable", "NativeIngestion"})
	want := []string{"all", "externaltable", "AutomatedFlows"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// The acceptance test can't tell an in-place update from destroy+create. At cluster scope a replace would drop the
// entry in between; at database scope database_name is the policy's owner, so the entry must move.
func TestManagedIdentityPolicyDatabaseNameForceNew(t *testing.T) {
	if resourceADXClusterManagedIdentityPolicy().Schema["database_name"].ForceNew {
		t.Error("cluster: database_name must not be ForceNew")
	}
	if !resourceADXDatabaseManagedIdentityPolicy().Schema["database_name"].ForceNew {
		t.Error("database: database_name must be ForceNew")
	}
}

func TestManagedIdentityPolicyTarget(t *testing.T) {
	if got := managedIdentityPolicyTarget("cluster", "db"); got != "cluster" {
		t.Errorf("cluster: got %q", got)
	}
	if got := managedIdentityPolicyTarget("database", "my-db"); got != "database ['my-db']" {
		t.Errorf("database: got %q", got)
	}
}

func TestValidateAllowedUsages(t *testing.T) {
	for _, tc := range []struct {
		usages  []interface{}
		wantErr bool
	}{
		{[]interface{}{"All"}, false},
		{[]interface{}{"ExternalTable", "AutomatedFlows"}, false},
		{[]interface{}{"all", "ExternalTable"}, true},
		{[]interface{}{"ExternalTable", "externaltable"}, true},
		{[]interface{}{"AutomatedFlows", "ExternalTable", "EXTERNALTABLE"}, true},
	} {
		if err := validateAllowedUsages(tc.usages); (err != nil) != tc.wantErr {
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

// The acceptance tests take over and finally delete the managed identity policy entries they touch (cluster and
// test databases): run them only against a dedicated test cluster, never a shared one.
// Most cases run for both scopes; the scope-specific ones follow below.

func TestAccADXClusterManagedIdentityPolicy_basic(t *testing.T) {
	testAccManagedIdentityPolicyBasic(t, "cluster")
}
func TestAccADXDatabaseManagedIdentityPolicy_basic(t *testing.T) {
	testAccManagedIdentityPolicyBasic(t, "database")
}

func TestAccADXClusterManagedIdentityPolicy_userAssigned(t *testing.T) {
	testAccManagedIdentityPolicyUserAssigned(t, "cluster")
}
func TestAccADXDatabaseManagedIdentityPolicy_userAssigned(t *testing.T) {
	testAccManagedIdentityPolicyUserAssigned(t, "database")
}

func TestAccADXClusterManagedIdentityPolicy_foreignEntries(t *testing.T) {
	testAccManagedIdentityPolicyForeignEntries(t, "cluster")
}
func TestAccADXDatabaseManagedIdentityPolicy_foreignEntries(t *testing.T) {
	testAccManagedIdentityPolicyForeignEntries(t, "database")
}

func TestAccADXClusterManagedIdentityPolicy_drift(t *testing.T) {
	testAccManagedIdentityPolicyDrift(t, "cluster")
}
func TestAccADXDatabaseManagedIdentityPolicy_drift(t *testing.T) {
	testAccManagedIdentityPolicyDrift(t, "database")
}

func TestAccADXClusterManagedIdentityPolicy_invalid(t *testing.T) {
	testAccManagedIdentityPolicyInvalid(t, "cluster")
}
func TestAccADXDatabaseManagedIdentityPolicy_invalid(t *testing.T) {
	testAccManagedIdentityPolicyInvalid(t, "database")
}

func testAccManagedIdentityPolicyBasic(t *testing.T, scope string) {
	databaseName := testAccDatabaseName()
	resourceName := "adx_" + scope + "_managed_identity_policy_entry.test"

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAccPreCheck(t) },
		Providers:    testAccProviders,
		CheckDestroy: testAccCheckManagedIdentityEntryInADX(scope, databaseName, "system", ""),
		Steps: []resource.TestStep{
			{
				Config: testAccManagedIdentityResource(scope, "test", databaseName, "system", `["ExternalTable"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "object_id", "system"),
					resource.TestCheckResourceAttr(resourceName, "allowed_usages.#", "1"),
					testAccCheckManagedIdentityEntryInADX(scope, databaseName, "system", "ExternalTable"),
				),
			},
			{
				Config: testAccManagedIdentityResource(scope, "test", databaseName, "system", `["ExternalTable", "AutomatedFlows"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "allowed_usages.#", "2"),
					testAccCheckManagedIdentityEntryInADX(scope, databaseName, "system", "AutomatedFlows, ExternalTable"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				// ADX stores `All`; the framework fails this step if the plan after apply is not empty.
				Config: testAccManagedIdentityResource(scope, "test", databaseName, "system", `["all"]`),
				Check:  testAccCheckManagedIdentityEntryInADX(scope, databaseName, "system", "All"),
			},
		},
	})
}

// Two entries side by side: changing the user-assigned one must leave the system one untouched.
func testAccManagedIdentityPolicyUserAssigned(t *testing.T, scope string) {
	uami := testAccManagedIdentityUAMI(t)
	databaseName := testAccDatabaseName()
	resourceName := "adx_" + scope + "_managed_identity_policy_entry.uami"
	config := func(usages string) string {
		return testAccManagedIdentityResource(scope, "test", databaseName, "system", `["ExternalTable"]`) +
			testAccManagedIdentityResource(scope, "uami", databaseName, uami, usages)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:  func() { testAccPreCheck(t) },
		Providers: testAccProviders,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccCheckManagedIdentityEntryInADX(scope, databaseName, "system", ""),
			testAccCheckManagedIdentityEntryInADX(scope, databaseName, uami, ""),
		),
		Steps: []resource.TestStep{
			{
				Config: config(`["NativeIngestion"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "object_id", uami),
					testAccCheckManagedIdentityEntryInADX(scope, databaseName, uami, "NativeIngestion"),
					testAccCheckManagedIdentityEntryInADX(scope, databaseName, "system", "ExternalTable"),
				),
			},
			{
				Config: config(`["NativeIngestion", "AutomatedFlows"]`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckManagedIdentityEntryInADX(scope, databaseName, uami, "AutomatedFlows, NativeIngestion"),
					testAccCheckManagedIdentityEntryInADX(scope, databaseName, "system", "ExternalTable"),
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

// Entries created before Terraform touches the policy: the foreign one must survive every change, the one for
// the managed identity is taken over and overwritten.
func testAccManagedIdentityPolicyForeignEntries(t *testing.T, scope string) {
	uami := testAccManagedIdentityUAMI(t)
	databaseName := testAccDatabaseName()
	t.Cleanup(func() { testAccSetManagedIdentityEntry(t, scope, databaseName, uami, "") })

	resource.Test(t, resource.TestCase{
		PreCheck:  func() { testAccPreCheck(t) },
		Providers: testAccProviders,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccCheckManagedIdentityEntryInADX(scope, databaseName, "system", ""),
			testAccCheckManagedIdentityEntryInADX(scope, databaseName, uami, "NativeIngestion"),
		),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					testAccSetManagedIdentityEntry(t, scope, databaseName, uami, "NativeIngestion")
					testAccSetManagedIdentityEntry(t, scope, databaseName, "system", "SqlRequest")
				},
				Config: testAccManagedIdentityResource(scope, "test", databaseName, "system", `["ExternalTable"]`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckManagedIdentityEntryInADX(scope, databaseName, "system", "ExternalTable"),
					testAccCheckManagedIdentityEntryInADX(scope, databaseName, uami, "NativeIngestion"),
				),
			},
			{
				Config: testAccManagedIdentityResource(scope, "test", databaseName, "system", `["ExternalTable", "AutomatedFlows"]`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckManagedIdentityEntryInADX(scope, databaseName, "system", "AutomatedFlows, ExternalTable"),
					testAccCheckManagedIdentityEntryInADX(scope, databaseName, uami, "NativeIngestion"),
				),
			},
		},
	})
}

// Changes made outside Terraform (entry deleted, usages changed) are detected and reverted on the next apply.
func testAccManagedIdentityPolicyDrift(t *testing.T, scope string) {
	databaseName := testAccDatabaseName()
	config := testAccManagedIdentityResource(scope, "test", databaseName, "system", `["ExternalTable"]`)

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAccPreCheck(t) },
		Providers:    testAccProviders,
		CheckDestroy: testAccCheckManagedIdentityEntryInADX(scope, databaseName, "system", ""),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check:  testAccCheckManagedIdentityEntryInADX(scope, databaseName, "system", "ExternalTable"),
			},
			{
				PreConfig: func() { testAccSetManagedIdentityEntry(t, scope, databaseName, "system", "") },
				Config:    config,
				Check:     testAccCheckManagedIdentityEntryInADX(scope, databaseName, "system", "ExternalTable"),
			},
			{
				PreConfig: func() { testAccSetManagedIdentityEntry(t, scope, databaseName, "system", "SqlRequest") },
				Config:    config,
				Check:     testAccCheckManagedIdentityEntryInADX(scope, databaseName, "system", "ExternalTable"),
			},
		},
	})
}

func testAccManagedIdentityPolicyInvalid(t *testing.T, scope string) {
	databaseName := testAccDatabaseName()
	notOnCluster := "00000000-0000-0000-0000-000000000001"

	resource.Test(t, resource.TestCase{
		PreCheck:  func() { testAccPreCheck(t) },
		Providers: testAccProviders,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccCheckManagedIdentityEntryInADX(scope, databaseName, "system", ""),
			testAccCheckManagedIdentityEntryInADX(scope, databaseName, notOnCluster, ""),
		),
		Steps: []resource.TestStep{
			{
				Config:      testAccManagedIdentityResource(scope, "test", databaseName, "not-a-uuid", `["ExternalTable"]`),
				ExpectError: regexp.MustCompile(`expected the value "system" or a valid UUID`),
			},
			{
				Config:      testAccManagedIdentityResource(scope, "test", databaseName, "system", `["All", "ExternalTable"]`),
				ExpectError: regexp.MustCompile("`All` must be used alone"),
			},
			{
				// Rejected at plan time: ADX would return one usage, so every plan would show a diff.
				Config:      testAccManagedIdentityResource(scope, "test", databaseName, "system", `["ExternalTable", "externaltable"]`),
				ExpectError: regexp.MustCompile(`usages are case-insensitive`),
			},
			{
				Config:      testAccManagedIdentityResource(scope, "test", databaseName, notOnCluster, `["ExternalTable"]`),
				ExpectError: regexp.MustCompile(`verify the managed identity is assigned to your cluster`),
			},
			{
				Config:      testAccManagedIdentityResource(scope, "test", databaseName, "system", `["NoSuchUsage"]`),
				ExpectError: regexp.MustCompile(`Invalid json object provided for ManagedIdentityPolicy`),
			},
		},
	})
}

// Cluster scope: object_id is ForceNew (old entry gone, new one present); database_name is only the command
// context and updates in place.
func TestAccADXClusterManagedIdentityPolicy_changeIdentityAndDatabase(t *testing.T) {
	uami := testAccManagedIdentityUAMI(t)
	secondDatabase := testAccManagedIdentitySecondDatabase(t)
	databaseName := testAccDatabaseName()
	resourceName := "adx_cluster_managed_identity_policy_entry.test"

	resource.Test(t, resource.TestCase{
		PreCheck:  func() { testAccPreCheck(t) },
		Providers: testAccProviders,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccCheckManagedIdentityEntryInADX("cluster", databaseName, "system", ""),
			testAccCheckManagedIdentityEntryInADX("cluster", databaseName, uami, ""),
		),
		Steps: []resource.TestStep{
			{
				Config: testAccManagedIdentityResource("cluster", "test", databaseName, "system", `["ExternalTable"]`),
				Check:  testAccCheckManagedIdentityEntryInADX("cluster", databaseName, "system", "ExternalTable"),
			},
			{
				Config: testAccManagedIdentityResource("cluster", "test", databaseName, uami, `["ExternalTable"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "object_id", uami),
					testAccCheckManagedIdentityEntryInADX("cluster", databaseName, "system", ""),
					testAccCheckManagedIdentityEntryInADX("cluster", databaseName, uami, "ExternalTable"),
				),
			},
			{
				Config: testAccManagedIdentityResource("cluster", "test", secondDatabase, uami, `["ExternalTable"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "database_name", secondDatabase),
					resource.TestMatchResourceAttr(resourceName, "id", regexp.MustCompile(`\|`+regexp.QuoteMeta(secondDatabase)+`\|`)),
					testAccCheckManagedIdentityEntryInADX("cluster", secondDatabase, uami, "ExternalTable"),
				),
			},
		},
	})
}

// Database scope: object_id and database_name are both ForceNew; changing database_name moves the entry.
func TestAccADXDatabaseManagedIdentityPolicy_changeIdentityAndDatabase(t *testing.T) {
	uami := testAccManagedIdentityUAMI(t)
	secondDatabase := testAccManagedIdentitySecondDatabase(t)
	databaseName := testAccDatabaseName()
	resourceName := "adx_database_managed_identity_policy_entry.test"

	resource.Test(t, resource.TestCase{
		PreCheck:  func() { testAccPreCheck(t) },
		Providers: testAccProviders,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccCheckManagedIdentityEntryInADX("database", databaseName, "system", ""),
			testAccCheckManagedIdentityEntryInADX("database", databaseName, uami, ""),
			testAccCheckManagedIdentityEntryInADX("database", secondDatabase, uami, ""),
		),
		Steps: []resource.TestStep{
			{
				Config: testAccManagedIdentityResource("database", "test", databaseName, "system", `["ExternalTable"]`),
				Check:  testAccCheckManagedIdentityEntryInADX("database", databaseName, "system", "ExternalTable"),
			},
			{
				Config: testAccManagedIdentityResource("database", "test", databaseName, uami, `["ExternalTable"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "object_id", uami),
					testAccCheckManagedIdentityEntryInADX("database", databaseName, "system", ""),
					testAccCheckManagedIdentityEntryInADX("database", databaseName, uami, "ExternalTable"),
				),
			},
			{
				Config: testAccManagedIdentityResource("database", "test", secondDatabase, uami, `["ExternalTable"]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "database_name", secondDatabase),
					testAccCheckManagedIdentityEntryInADX("database", databaseName, uami, ""),
					testAccCheckManagedIdentityEntryInADX("database", secondDatabase, uami, "ExternalTable"),
				),
			},
		},
	})
}

// The cluster policy and each database's policy are separate lists: entries for the same identity at the other
// scope or in another database must stay untouched through create, update and destroy.
func TestAccADXDatabaseManagedIdentityPolicy_independentScopes(t *testing.T) {
	secondDatabase := testAccManagedIdentitySecondDatabase(t)
	databaseName := testAccDatabaseName()
	t.Cleanup(func() {
		testAccSetManagedIdentityEntry(t, "cluster", databaseName, "system", "")
		testAccSetManagedIdentityEntry(t, "database", secondDatabase, "system", "")
	})
	config := func(usages string) string {
		return testAccManagedIdentityResource("database", "test", databaseName, "system", usages)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:  func() { testAccPreCheck(t) },
		Providers: testAccProviders,
		CheckDestroy: resource.ComposeTestCheckFunc(
			testAccCheckManagedIdentityEntryInADX("database", databaseName, "system", ""),
			testAccCheckManagedIdentityEntryInADX("cluster", databaseName, "system", "NativeIngestion"),
			testAccCheckManagedIdentityEntryInADX("database", secondDatabase, "system", "SqlRequest"),
		),
		Steps: []resource.TestStep{
			{
				PreConfig: func() {
					testAccSetManagedIdentityEntry(t, "cluster", databaseName, "system", "NativeIngestion")
					testAccSetManagedIdentityEntry(t, "database", secondDatabase, "system", "SqlRequest")
				},
				Config: config(`["ExternalTable"]`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckManagedIdentityEntryInADX("database", databaseName, "system", "ExternalTable"),
					testAccCheckManagedIdentityEntryInADX("cluster", databaseName, "system", "NativeIngestion"),
					testAccCheckManagedIdentityEntryInADX("database", secondDatabase, "system", "SqlRequest"),
				),
			},
			{
				Config: config(`["ExternalTable", "AutomatedFlows"]`),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckManagedIdentityEntryInADX("database", databaseName, "system", "AutomatedFlows, ExternalTable"),
					testAccCheckManagedIdentityEntryInADX("cluster", databaseName, "system", "NativeIngestion"),
					testAccCheckManagedIdentityEntryInADX("database", secondDatabase, "system", "SqlRequest"),
				),
			},
		},
	})
}

func testAccManagedIdentitySecondDatabase(t *testing.T) string {
	v := os.Getenv("ADX_TEST_SECOND_DATABASE")
	if v == "" {
		t.Skip("ADX_TEST_SECOND_DATABASE must be set to a second database on the test cluster")
	}
	return v
}

func testAccManagedIdentityResource(scope string, name string, databaseName string, objectId string, usages string) string {
	return fmt.Sprintf(`
	resource "adx_%s_managed_identity_policy_entry" "%s" {
		database_name  = "%s"
		object_id      = "%s"
		allowed_usages = %s
	}
	`, scope, name, databaseName, objectId, usages)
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
func testAccSetManagedIdentityEntry(t *testing.T, scope string, databaseName string, objectId string, usages string) {
	t.Helper()
	var entry *managedIdentityPolicyEntry
	if usages != "" {
		entry = &managedIdentityPolicyEntry{ObjectId: objectId, AllowedUsages: usages}
	}
	if err := updateManagedIdentityPolicy(context.Background(), testAccManagedIdentityMeta, GetTestClusterConfig(), scope, databaseName, objectId, entry); err != nil {
		t.Fatalf("setting managed identity policy entry for %s outside Terraform: %+v", objectId, err)
	}
}

// testAccCheckManagedIdentityEntryInADX checks the entry as ADX stores it; empty usages means it must not exist.
func testAccCheckManagedIdentityEntryInADX(scope string, databaseName string, objectId string, usages string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		entries, err := readManagedIdentityPolicy(context.Background(), testAccManagedIdentityMeta, GetTestClusterConfig(), scope, databaseName)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if !e.matches(objectId) {
				continue
			}
			if usages == "" {
				return fmt.Errorf("%s managed identity policy entry for %s still exists", scope, objectId)
			}
			if got, want := normalizeUsages(e.AllowedUsages), normalizeUsages(usages); got != want {
				return fmt.Errorf("%s managed identity policy entry for %s: got AllowedUsages %q, want %q", scope, objectId, got, want)
			}
			return nil
		}
		if usages != "" {
			return fmt.Errorf("%s managed identity policy entry for %s not found", scope, objectId)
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
