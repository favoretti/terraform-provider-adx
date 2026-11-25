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

// The policy is one list per cluster, rewritten as a whole on every change, so writes must not interleave.
var clusterManagedIdentityPolicyMu sync.Mutex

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
	return &schema.Resource{
		CreateContext: resourceADXClusterManagedIdentityPolicyCreateUpdate,
		ReadContext:   resourceADXClusterManagedIdentityPolicyRead,
		UpdateContext: resourceADXClusterManagedIdentityPolicyCreateUpdate,
		DeleteContext: resourceADXClusterManagedIdentityPolicyDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},

		Schema: map[string]*schema.Schema{
			"cluster": getClusterConfigInputSchema(),
			"database_name": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: validate.StringIsNotEmpty,
				// Not ForceNew: the policy is cluster-level, and a replace would drop the entry between destroy and create.
				Description: "Database name used as context for the management command. The policy is cluster-level.",
			},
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
			if err := validateAllUsageAlone(d.Get("allowed_usages").(*schema.Set).List()); err != nil {
				return err
			}
			return clusterConfigCustomDiff(ctx, d, meta)
		},
	}
}

func resourceADXClusterManagedIdentityPolicyCreateUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	clusterConfig := getAndExpandClusterConfigWithDefaults(ctx, d, meta)
	databaseName := d.Get("database_name").(string)
	objectId := d.Get("object_id").(string)

	var usages []string
	for _, u := range d.Get("allowed_usages").(*schema.Set).List() {
		usages = append(usages, u.(string))
	}
	sort.Strings(usages)
	entry := &managedIdentityPolicyEntry{ObjectId: objectId, AllowedUsages: strings.Join(usages, ", ")}

	if err := updateClusterManagedIdentityPolicy(ctx, meta, clusterConfig, databaseName, objectId, entry); err != nil {
		return diag.Errorf("error creating/updating cluster managed identity policy for %q: %+v", objectId, err)
	}

	d.SetId(buildADXResourceId(clusterConfig.URI, databaseName, "cluster_managed_identity", objectId))

	return resourceADXClusterManagedIdentityPolicyRead(ctx, d, meta)
}

func resourceADXClusterManagedIdentityPolicyRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	clusterConfig := getAndExpandClusterConfigWithDefaults(ctx, d, meta)

	id, err := parseADXClusterManagedIdentityPolicyID(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	entries, err := readClusterManagedIdentityPolicy(ctx, meta, clusterConfig, id.DatabaseName)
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

func resourceADXClusterManagedIdentityPolicyDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	clusterConfig := getAndExpandClusterConfigWithDefaults(ctx, d, meta)

	id, err := parseADXClusterManagedIdentityPolicyID(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	if err := updateClusterManagedIdentityPolicy(ctx, meta, clusterConfig, id.DatabaseName, id.Name, nil); err != nil {
		return diag.Errorf("error deleting cluster managed identity policy for %q: %+v", id.Name, err)
	}

	d.SetId("")
	return nil
}

func parseADXClusterManagedIdentityPolicyID(input string) (*adxResourceId, error) {
	return parseADXResourceID(input, 4, 0, 1, 2, 3)
}

// validateAllUsageAlone rejects `All` next to other usages: ADX stores only `All`, which would show a diff on every plan.
func validateAllUsageAlone(usages []interface{}) error {
	for _, u := range usages {
		if len(usages) > 1 && strings.EqualFold(u.(string), "All") {
			return fmt.Errorf("allowed_usages: `All` must be used alone, ADX drops all other usages next to it")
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

func readClusterManagedIdentityPolicy(ctx context.Context, meta interface{}, clusterConfig *ClusterConfig, databaseName string) ([]managedIdentityPolicyEntry, error) {
	resultSet, err := queryADXMgmtAndParse[ADXManagedIdentityPolicy](ctx, meta, clusterConfig, databaseName, ".show cluster policy managed_identity")
	if err != nil {
		return nil, fmt.Errorf("error reading cluster managed identity policy: %+v", err)
	}
	if len(resultSet) == 0 || resultSet[0].Policy == "" || resultSet[0].Policy == "null" {
		return nil, nil
	}

	var entries []managedIdentityPolicyEntry
	if err := json.Unmarshal([]byte(resultSet[0].Policy), &entries); err != nil {
		return nil, fmt.Errorf("error parsing cluster managed identity policy: %+v", err)
	}
	return entries, nil
}

// updateClusterManagedIdentityPolicy replaces (or with a nil entry removes) the item for objectId and leaves all other items untouched.
// .alter-merge can't be used: it unions AllowedUsages, so usages could never be removed, and there is no per-identity delete.
func updateClusterManagedIdentityPolicy(ctx context.Context, meta interface{}, clusterConfig *ClusterConfig, databaseName string, objectId string, entry *managedIdentityPolicyEntry) error {
	clusterManagedIdentityPolicyMu.Lock()
	defer clusterManagedIdentityPolicyMu.Unlock()

	current, err := readClusterManagedIdentityPolicy(ctx, meta, clusterConfig, databaseName)
	if err != nil {
		return err
	}

	merged := mergeManagedIdentityEntries(current, objectId, entry)
	if entry == nil && len(merged) == len(current) {
		// Entry already gone: writing anyway could fail on a stale foreign entry.
		return nil
	}

	statement := ".delete cluster policy managed_identity"
	if len(merged) > 0 {
		policyJSON, err := json.Marshal(merged)
		if err != nil {
			return err
		}
		statement = fmt.Sprintf(".alter cluster policy managed_identity ```%s```", policyJSON)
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
