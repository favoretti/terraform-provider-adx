package adx

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/favoretti/terraform-provider-adx/adx/validate"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// Each policy is one list, rewritten as a whole on every change, so writes must not interleave.
// One lock for cluster and all databases: these writes are rare, per-policy locks aren't worth it.
var managedIdentityPolicyMu sync.Mutex

type ADXManagedIdentityPolicy struct {
	EntityName string
	Policy     string
}

type managedIdentityPolicyEntry struct {
	ObjectId      string
	IsSystem      bool `json:",omitempty"`
	AllowedUsages string
}

func resourceADXClusterManagedIdentityPolicy() *schema.Resource {
	return resourceADXManagedIdentityPolicy("cluster")
}

func resourceADXDatabaseManagedIdentityPolicy() *schema.Resource {
	return resourceADXManagedIdentityPolicy("database")
}

// resourceADXManagedIdentityPolicy manages one identity's entry in the managed identity policy of the cluster or of database_name (scope).
func resourceADXManagedIdentityPolicy(scope string) *schema.Resource {
	databaseName := &schema.Schema{
		Type:             schema.TypeString,
		Required:         true,
		ValidateDiagFunc: validate.StringIsNotEmpty,
		// Not ForceNew: the policy is cluster-level, and a replace would drop the entry between destroy and create.
		Description: "Database name used as context for the management command. The policy is cluster-level.",
	}
	if scope == "database" {
		databaseName.ForceNew = true
		databaseName.Description = "Database whose managed identity policy holds the entry."
	}

	return &schema.Resource{
		CreateContext: func(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
			return resourceADXManagedIdentityPolicyCreateUpdate(ctx, d, meta, scope)
		},
		ReadContext: func(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
			return resourceADXManagedIdentityPolicyRead(ctx, d, meta, scope)
		},
		UpdateContext: func(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
			return resourceADXManagedIdentityPolicyCreateUpdate(ctx, d, meta, scope)
		},
		DeleteContext: func(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
			return resourceADXManagedIdentityPolicyDelete(ctx, d, meta, scope)
		},
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},

		Schema: map[string]*schema.Schema{
			"cluster":       getClusterConfigInputSchema(),
			"database_name": databaseName,
			"object_id": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				ValidateDiagFunc: validate.StringIsSystemOrUUID,
				// The import ID may differ in case from the config; without this, ForceNew would replace the entry.
				DiffSuppressFunc: func(_, old, new string, _ *schema.ResourceData) bool { return strings.EqualFold(old, new) },
				Description:      "Object (principal) ID of a managed identity assigned to the cluster, or `system` for the cluster's system-assigned identity.",
			},
			"allowed_usages": {
				Type:     schema.TypeSet,
				Required: true,
				MinItems: 1,
				Elem: &schema.Schema{
					Type: schema.TypeString,
					// One usage per element: "A,B" would be read back as two usages and diff on every plan.
					ValidateDiagFunc: validate.StringMatch(regexp.MustCompile(`^[A-Za-z]+$`), "one usage per element, e.g. ExternalTable"),
				},
				Description: "Usages allowed for this identity, e.g. `ExternalTable`, `AutomatedFlows`, `NativeIngestion` or `All`.",
			},
		},
		CustomizeDiff: func(ctx context.Context, d *schema.ResourceDiff, meta interface{}) error {
			if err := validateAllowedUsages(d.Get("allowed_usages").(*schema.Set).List()); err != nil {
				return err
			}
			return clusterConfigCustomDiff(ctx, d, meta)
		},
	}
}

func resourceADXManagedIdentityPolicyCreateUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}, scope string) diag.Diagnostics {
	clusterConfig := getAndExpandClusterConfigWithDefaults(ctx, d, meta)
	databaseName := d.Get("database_name").(string)
	objectId := d.Get("object_id").(string)

	var usages []string
	for _, u := range d.Get("allowed_usages").(*schema.Set).List() {
		usages = append(usages, u.(string))
	}
	sort.Strings(usages)
	entry := &managedIdentityPolicyEntry{ObjectId: objectId, AllowedUsages: strings.Join(usages, ", ")}

	if err := updateManagedIdentityPolicy(ctx, meta, clusterConfig, scope, databaseName, objectId, entry); err != nil {
		return diag.Errorf("error creating/updating %s managed identity policy for %q: %+v", scope, objectId, err)
	}

	d.SetId(buildADXResourceId(clusterConfig.URI, databaseName, scope+"_managed_identity", objectId))

	return resourceADXManagedIdentityPolicyRead(ctx, d, meta, scope)
}

func resourceADXManagedIdentityPolicyRead(ctx context.Context, d *schema.ResourceData, meta interface{}, scope string) diag.Diagnostics {
	clusterConfig := getAndExpandClusterConfigWithDefaults(ctx, d, meta)

	id, err := parseADXManagedIdentityPolicyID(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	entries, err := readManagedIdentityPolicy(ctx, meta, clusterConfig, scope, id.DatabaseName)
	if err != nil {
		return diag.FromErr(err)
	}

	var found *managedIdentityPolicyEntry
	for i := range entries {
		if entries[i].matches(id.Name) {
			found = &entries[i]
			break
		}
	}
	if found == nil {
		d.SetId("")
		return nil
	}

	var usages []string
	for _, u := range strings.Split(found.AllowedUsages, ",") {
		if u = strings.TrimSpace(u); u != "" {
			usages = append(usages, u)
		}
	}

	d.Set("database_name", id.DatabaseName)
	d.Set("object_id", id.Name)
	d.Set("allowed_usages", keepUsageSpelling(usages, d.Get("allowed_usages").(*schema.Set).List()))

	return nil
}

func resourceADXManagedIdentityPolicyDelete(ctx context.Context, d *schema.ResourceData, meta interface{}, scope string) diag.Diagnostics {
	clusterConfig := getAndExpandClusterConfigWithDefaults(ctx, d, meta)

	id, err := parseADXManagedIdentityPolicyID(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	if err := updateManagedIdentityPolicy(ctx, meta, clusterConfig, scope, id.DatabaseName, id.Name, nil); err != nil {
		return diag.Errorf("error deleting %s managed identity policy for %q: %+v", scope, id.Name, err)
	}

	d.SetId("")
	return nil
}

func parseADXManagedIdentityPolicyID(input string) (*adxResourceId, error) {
	return parseADXResourceID(input, 4, 0, 1, 2, 3)
}

// validateAllowedUsages rejects usage combinations that would show a diff on every plan: ADX stores only `All` next to
// other usages, and usages differing only in case collapse into one when read back.
func validateAllowedUsages(usages []interface{}) error {
	for i, u := range usages {
		if len(usages) > 1 && strings.EqualFold(u.(string), "All") {
			return fmt.Errorf("allowed_usages: `All` must be used alone, ADX drops all other usages next to it")
		}
		for _, other := range usages[:i] {
			if strings.EqualFold(u.(string), other.(string)) {
				return fmt.Errorf("allowed_usages: %q and %q are the same usage, usages are case-insensitive", other, u)
			}
		}
	}
	return nil
}

// keepUsageSpelling returns the usages read from ADX, spelled as in prior where they differ only in case.
// ADX normalizes casing (`all` is stored as `All`), which would otherwise show a diff on every plan.
func keepUsageSpelling(fromADX []string, prior []interface{}) []string {
	for i, u := range fromADX {
		for _, p := range prior {
			if strings.EqualFold(u, p.(string)) {
				fromADX[i] = p.(string)
			}
		}
	}
	return fromADX
}

// matches compares an entry read from ADX against a configured object_id; `system` is returned as the real ObjectId with IsSystem set.
func (e managedIdentityPolicyEntry) matches(objectId string) bool {
	if strings.EqualFold(objectId, "system") {
		return e.IsSystem
	}
	return strings.EqualFold(e.ObjectId, objectId)
}

// managedIdentityPolicyTarget is the entity in the policy commands: `cluster` or `database ['<name>']`.
func managedIdentityPolicyTarget(scope string, databaseName string) string {
	if scope == "database" {
		return "database " + escapeEntityName(databaseName)
	}
	return "cluster"
}

func readManagedIdentityPolicy(ctx context.Context, meta interface{}, clusterConfig *ClusterConfig, scope string, databaseName string) ([]managedIdentityPolicyEntry, error) {
	target := managedIdentityPolicyTarget(scope, databaseName)
	resultSet, err := queryADXMgmtAndParse[ADXManagedIdentityPolicy](ctx, meta, clusterConfig, databaseName, fmt.Sprintf(".show %s policy managed_identity", target))
	if err != nil {
		return nil, fmt.Errorf("error reading %s managed identity policy: %+v", target, err)
	}
	if len(resultSet) == 0 || resultSet[0].Policy == "" || resultSet[0].Policy == "null" {
		return nil, nil
	}

	var entries []managedIdentityPolicyEntry
	if err := json.Unmarshal([]byte(resultSet[0].Policy), &entries); err != nil {
		return nil, fmt.Errorf("error parsing %s managed identity policy: %+v", target, err)
	}
	return entries, nil
}

// updateManagedIdentityPolicy replaces (or with a nil entry removes) the item for objectId and leaves all other items untouched.
// .alter-merge can't be used: it unions AllowedUsages, so usages could never be removed, and there is no per-identity delete.
func updateManagedIdentityPolicy(ctx context.Context, meta interface{}, clusterConfig *ClusterConfig, scope string, databaseName string, objectId string, entry *managedIdentityPolicyEntry) error {
	managedIdentityPolicyMu.Lock()
	defer managedIdentityPolicyMu.Unlock()

	current, err := readManagedIdentityPolicy(ctx, meta, clusterConfig, scope, databaseName)
	if err != nil {
		return err
	}

	merged := mergeManagedIdentityEntries(current, objectId, entry)
	if entry == nil && len(merged) == len(current) {
		// Entry already gone: writing anyway could fail on a stale foreign entry.
		return nil
	}

	target := managedIdentityPolicyTarget(scope, databaseName)
	statement := fmt.Sprintf(".delete %s policy managed_identity", target)
	if len(merged) > 0 {
		policyJSON, err := json.Marshal(merged)
		if err != nil {
			return err
		}
		statement = fmt.Sprintf(".alter %s policy managed_identity ```%s```", target, policyJSON)
	}

	resp, err := queryADXMgmt(ctx, meta, clusterConfig, databaseName, statement)
	if err != nil {
		return err
	}
	resp.Stop()
	return nil
}

// mergeManagedIdentityEntries returns the policy items to write back: every item except objectId's, plus entry if non-nil.
func mergeManagedIdentityEntries(current []managedIdentityPolicyEntry, objectId string, entry *managedIdentityPolicyEntry) []managedIdentityPolicyEntry {
	var merged []managedIdentityPolicyEntry
	for _, e := range current {
		if e.matches(objectId) {
			continue
		}
		writeId := e.ObjectId
		if e.IsSystem {
			writeId = "system"
		}
		merged = append(merged, managedIdentityPolicyEntry{ObjectId: writeId, AllowedUsages: e.AllowedUsages})
	}
	if entry != nil {
		merged = append(merged, managedIdentityPolicyEntry{ObjectId: entry.ObjectId, AllowedUsages: entry.AllowedUsages})
	}
	return merged
}
