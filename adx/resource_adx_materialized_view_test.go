package adx

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
)

type ADXMaterializedViewTestResource struct{}

func TestAccMaterializedView(t *testing.T) {
	var entity ADXMaterializedView
	tableName := "MvTest1"
	r := ADXMaterializedViewTestResource{}
	rtcBuilder := BuildResourceTestContext[ADXMaterializedView]()
	rtc, _ := rtcBuilder.Test(t).Type("adx_materialized_view").
		DatabaseName(testAccDatabaseName()).
		EntityType("materializedview").
		ReadStatementFunc(func(id string) (string, error) {
			viewId, err := parseADXMaterializedViewID(id)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf(".show materialized-views | where Name == '%s' | extend Lookback=tostring(Lookback), IsHealthy=tolower(tostring(IsHealthy)), IsEnabled=tolower(tostring(IsEnabled)), AutoUpdateSchema=tolower(tostring(AutoUpdateSchema)), EffectiveDateTime", viewId.Name), nil
		}).Build()

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAccPreCheck(t) },
		Providers:    testAccProviders,
		CheckDestroy: rtc.GetTestCheckEntityDestroyed(),
		Steps: []resource.TestStep{
			{
				Config: r.basicMv(rtc, tableName, ""),
				Check: resource.ComposeTestCheckFunc(
					rtc.GetTestCheckEntityExists(&entity),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "name", rtc.EntityName),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "database_name", rtc.DatabaseName),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "source_table_name", tableName),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "folder", ""),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "docstring", ""),
					rtc.CheckQueryResultSize(rtc.EntityName, 6, "Materialized view query check"),
				),
			},
			{
				Config: r.basicMv(rtc, tableName, "| extend newcol = 1"),
				Check: resource.ComposeTestCheckFunc(
					rtc.GetTestCheckEntityExists(&entity),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "name", rtc.EntityName),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "database_name", rtc.DatabaseName),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "source_table_name", tableName),
					rtc.CheckQueryResultSize(rtc.EntityName, 6, "Materialized view query check"),
				),
			},
			{
				ResourceName:            rtc.GetTFName(),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"allow_mv_without_rls", "async", "backfill", "update_extents_creation_time", "max_source_records_for_single_ingest", "concurrency"},
			},
		},
	})
}

func TestAccMaterializedView_RLSSourceTable(t *testing.T) {
	var entity ADXMaterializedView
	tableName := "MvTest1RLS"
	r := ADXMaterializedViewTestResource{}
	rtcBuilder := BuildResourceTestContext[ADXMaterializedView]()
	rtc, _ := rtcBuilder.Test(t).Type("adx_materialized_view").
		DatabaseName(testAccDatabaseName()).
		EntityType("materializedview").
		ReadStatementFunc(func(id string) (string, error) {
			viewId, err := parseADXMaterializedViewID(id)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf(".show materialized-views | where Name == '%s' | extend Lookback=tostring(Lookback), IsHealthy=tolower(tostring(IsHealthy)), IsEnabled=tolower(tostring(IsEnabled)), AutoUpdateSchema=tolower(tostring(AutoUpdateSchema)), EffectiveDateTime", viewId.Name), nil
		}).Build()

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAccPreCheck(t) },
		Providers:    testAccProviders,
		CheckDestroy: rtc.GetTestCheckEntityDestroyed(),
		Steps: []resource.TestStep{
			{
				Config: r.mvRLSTable(rtc, tableName, ""),
				Check: resource.ComposeTestCheckFunc(
					rtc.GetTestCheckEntityExists(&entity),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "name", rtc.EntityName),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "database_name", rtc.DatabaseName),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "source_table_name", tableName),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "folder", "iamafolder"),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "docstring", "alwaysuptodate"),
					rtc.CheckQueryResultSize(rtc.EntityName, 6, "Materialized view query check"),
				),
			},
			{
				Config: r.mvRLSTable(rtc, tableName, "| extend newcol = 1"),
				Check: resource.ComposeTestCheckFunc(
					rtc.GetTestCheckEntityExists(&entity),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "name", rtc.EntityName),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "database_name", rtc.DatabaseName),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "source_table_name", tableName),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "folder", "iamafolder"),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "docstring", "alwaysuptodate"),
					rtc.CheckQueryResultSize(rtc.EntityName, 6, "Materialized view query check"),
				),
			},
			{
				ResourceName:            rtc.GetTFName(),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"allow_mv_without_rls", "async", "backfill", "update_extents_creation_time", "max_source_records_for_single_ingest", "concurrency"},
			},
		},
	})
}

func TestAccMaterializedView_BackfillAsync(t *testing.T) {
	var entity ADXMaterializedView
	tableName := "MvTest1BackfillAsync"
	r := ADXMaterializedViewTestResource{}
	rtcBuilder := BuildResourceTestContext[ADXMaterializedView]()
	rtc, _ := rtcBuilder.Test(t).Type("adx_materialized_view").
		DatabaseName(testAccDatabaseName()).
		EntityType("materializedview").
		ReadStatementFunc(func(id string) (string, error) {
			viewId, err := parseADXMaterializedViewID(id)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf(".show materialized-views | where Name == '%s' | extend Lookback=tostring(Lookback), IsHealthy=tolower(tostring(IsHealthy)), IsEnabled=tolower(tostring(IsEnabled)), AutoUpdateSchema=tolower(tostring(AutoUpdateSchema)), EffectiveDateTime", viewId.Name), nil
		}).Build()

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAccPreCheck(t) },
		Providers:    testAccProviders,
		CheckDestroy: rtc.GetTestCheckEntityDestroyed(),
		Steps: []resource.TestStep{
			{
				Config: r.mvAsyncBackfillTable(rtc, tableName, ""),
				Check: resource.ComposeTestCheckFunc(
					rtc.GetTestCheckEntityExists(&entity),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "name", rtc.EntityName),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "database_name", rtc.DatabaseName),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "source_table_name", tableName),
					rtc.CheckQueryResultSize(rtc.EntityName, 6, "Materialized view query check"),
				),
			},
			{
				Config: r.mvAsyncBackfillTable(rtc, tableName, "| extend newcol = 1"),
				Check: resource.ComposeTestCheckFunc(
					rtc.GetTestCheckEntityExists(&entity),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "name", rtc.EntityName),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "database_name", rtc.DatabaseName),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "source_table_name", tableName),
					rtc.CheckQueryResultSize(rtc.EntityName, 6, "Materialized view query check"),
				),
			},
			{
				ResourceName:            rtc.GetTFName(),
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"allow_mv_without_rls", "async", "backfill", "update_extents_creation_time", "max_source_records_for_single_ingest", "concurrency"},
			},
		},
	})
}

// Resetting auto_update_schema to false or removing folder/docstring must reach ADX, which keeps omitted properties on .alter.
func TestAccMaterializedView_ResetProperties(t *testing.T) {
	var entity ADXMaterializedView
	tableName := "MvTest1Reset"
	r := ADXMaterializedViewTestResource{}
	rtcBuilder := BuildResourceTestContext[ADXMaterializedView]()
	rtc, _ := rtcBuilder.Test(t).Type("adx_materialized_view").
		DatabaseName(testAccDatabaseName()).
		EntityType("materializedview").
		ReadStatementFunc(func(id string) (string, error) {
			viewId, err := parseADXMaterializedViewID(id)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf(".show materialized-views | where Name == '%s' | extend Lookback=tostring(Lookback), IsHealthy=tolower(tostring(IsHealthy)), IsEnabled=tolower(tostring(IsEnabled)), AutoUpdateSchema=tolower(tostring(AutoUpdateSchema)), EffectiveDateTime", viewId.Name), nil
		}).Build()

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAccPreCheck(t) },
		Providers:    testAccProviders,
		CheckDestroy: rtc.GetTestCheckEntityDestroyed(),
		Steps: []resource.TestStep{
			{
				Config: r.mvWithAttributes(rtc, tableName, `
		auto_update_schema = true
		folder             = "iamafolder"
		docstring          = "alwaysuptodate"`),
				Check: resource.ComposeTestCheckFunc(
					rtc.GetTestCheckEntityExists(&entity),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "auto_update_schema", "true"),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "folder", "iamafolder"),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "docstring", "alwaysuptodate"),
				),
			},
			{
				Config: r.mvWithAttributes(rtc, tableName, ""),
				Check: resource.ComposeTestCheckFunc(
					rtc.GetTestCheckEntityExists(&entity),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "auto_update_schema", "false"),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "folder", ""),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "docstring", ""),
				),
			},
		},
	})
}

// Backfill-only properties must not diff on an existing view, but must be applied when the view is replaced.
func TestAccMaterializedView_CreateOnlyProperties(t *testing.T) {
	var entity ADXMaterializedView
	tableName := "MvTest1CreateOnly"
	r := ADXMaterializedViewTestResource{}
	rtcBuilder := BuildResourceTestContext[ADXMaterializedView]()
	rtc, _ := rtcBuilder.Test(t).Type("adx_materialized_view").
		DatabaseName(testAccDatabaseName()).
		EntityType("materializedview").
		ReadStatementFunc(func(id string) (string, error) {
			viewId, err := parseADXMaterializedViewID(id)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf(".show materialized-views | where Name == '%s' | extend Lookback=tostring(Lookback), IsHealthy=tolower(tostring(IsHealthy)), IsEnabled=tolower(tostring(IsEnabled)), AutoUpdateSchema=tolower(tostring(AutoUpdateSchema)), EffectiveDateTime", viewId.Name), nil
		}).Build()

	resource.Test(t, resource.TestCase{
		PreCheck:     func() { testAccPreCheck(t) },
		Providers:    testAccProviders,
		CheckDestroy: rtc.GetTestCheckEntityDestroyed(),
		Steps: []resource.TestStep{
			{
				Config: r.mvCreateOnly(rtc, tableName, rtc.EntityName, false, 2),
				Check: resource.ComposeTestCheckFunc(
					rtc.GetTestCheckEntityExists(&entity),
					// Without backfill the view only covers data ingested after its creation.
					rtc.CheckQueryResultSize(rtc.EntityName, 0, "Materialized view without backfill"),
				),
			},
			{
				Config:   r.mvCreateOnly(rtc, tableName, rtc.EntityName, true, 4),
				PlanOnly: true,
			},
			{
				// Renaming forces a replacement, which must create the new view with the configured backfill.
				Config: r.mvCreateOnly(rtc, tableName, rtc.EntityName+"r", true, 4),
				Check: resource.ComposeTestCheckFunc(
					rtc.GetTestCheckEntityExists(&entity),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "backfill", "true"),
					resource.TestCheckResourceAttr(rtc.GetTFName(), "concurrency", "4"),
					rtc.CheckQueryResultSize(rtc.EntityName+"r", 6, "Materialized view backfilled on replacement"),
				),
			},
		},
	})
}

func (this ADXMaterializedViewTestResource) mvCreateOnly(rtc *ResourceTestContext[ADXMaterializedView], tableName string, viewName string, backfill bool, concurrency int) string {
	return fmt.Sprintf(`
	%s

	resource "%s" "%s" {
		name              = "%s"
		database_name     = "%s"
		source_table_name = adx_table.%s.name
		query             = "${adx_table.%s.name} | summarize arg_max(score,*) by team"
		backfill          = %t
		concurrency       = %d
	  }
	`, this.basicTable(rtc, tableName), rtc.Type, rtc.Label, viewName, rtc.DatabaseName, rtc.Label, rtc.Label, backfill, concurrency)
}

func (this ADXMaterializedViewTestResource) basicMv(rtc *ResourceTestContext[ADXMaterializedView], tableName string, extraClause string) string {
	return fmt.Sprintf(`
	%s

	resource "%s" "%s" {
		name              						= "%s"
		database_name     						= "%s"
		source_table_name 						= adx_table.%s.name
		backfill          						= true
		query             						= "${adx_table.%s.name} %s | summarize arg_max(score,*) by team"
		max_source_records_for_single_ingest 	= 3000000
		concurrency								= 2
	  }
	`, this.basicTable(rtc, tableName), rtc.Type, rtc.Label, rtc.EntityName, rtc.DatabaseName, rtc.Label, rtc.Label, extraClause)
}

func (this ADXMaterializedViewTestResource) mvWithAttributes(rtc *ResourceTestContext[ADXMaterializedView], tableName string, attributes string) string {
	return fmt.Sprintf(`
	%s

	resource "%s" "%s" {
		name              = "%s"
		database_name     = "%s"
		source_table_name = adx_table.%s.name
		query             = "${adx_table.%s.name} | summarize arg_max(score,*) by team"
		%s
	  }
	`, this.basicTable(rtc, tableName), rtc.Type, rtc.Label, rtc.EntityName, rtc.DatabaseName, rtc.Label, rtc.Label, attributes)
}

func (this ADXMaterializedViewTestResource) mvRLSTable(rtc *ResourceTestContext[ADXMaterializedView], tableName string, extraClause string) string {
	return fmt.Sprintf(`
	%s

	resource "%s" "%s" {
		name                 					= "%s"
		database_name        					= "%s"
		source_table_name    					= adx_table.%s.name
		backfill             					= true
		query                					= "${adx_table.%s.name} %s | summarize arg_max(score,*) by team"
		allow_mv_without_rls 					= true
		folder     			 					= "iamafolder"
		docstring     	     					= "alwaysuptodate"
		max_source_records_for_single_ingest 	= 3000000
		concurrency								= 2
	  }
	`, this.rlsTable(rtc, tableName), rtc.Type, rtc.Label, rtc.EntityName, rtc.DatabaseName, rtc.Label, rtc.Label, extraClause)
}

func (this ADXMaterializedViewTestResource) mvAsyncBackfillTable(rtc *ResourceTestContext[ADXMaterializedView], tableName string, extraClause string) string {
	return fmt.Sprintf(`
	%s

	resource "%s" "%s" {
		name                 					= "%s"
		database_name        					= "%s"
		source_table_name    					= adx_table.%s.name
		backfill             					= true
		async     			 					= true
		query                					= "${adx_table.%s.name} %s | summarize arg_max(score,*) by team"
		max_source_records_for_single_ingest 	= 3000000
		concurrency								= 2

		timeouts {
			create = "1m"
		}
	  }
	`, this.basicTable(rtc, tableName), rtc.Type, rtc.Label, rtc.EntityName, rtc.DatabaseName, rtc.Label, rtc.Label, extraClause)
}

func (this ADXMaterializedViewTestResource) basicTable(rtc *ResourceTestContext[ADXMaterializedView], tableName string) string {
	return fmt.Sprintf(`
	resource "adx_table" "%s" {
		database_name    = "%s"
		name             = "%s"
		from_query {
			query = <<EOT
				let T = datatable(team:string, year: string, score:int)
				[
					"wildcats","1996",89,
					"wildcats","1997",44,
					"bears","1996",34,
					"bears","1997",77,
					"eagles","1996",65,
					"eagles","1997",62,
					"lizards","1996",96,
					"lizards","1997",56,
					"tigers","1997",20,
					"tigers","1996",90,
					"lions","1996",81,
					"lions","1997",34
				];
				T
			EOT
			append = false
		}
	}
	`, rtc.Label, rtc.DatabaseName, tableName)
}

func (this ADXMaterializedViewTestResource) rlsTable(rtc *ResourceTestContext[ADXMaterializedView], tableName string) string {
	return fmt.Sprintf(`
	%s

	resource "adx_function" "%s" {
		database_name = "%s"
		name          = "test_rls_function_mv"
		body          = "{${adx_table.%s.name} | where year == '1996'}"
	}
	  
	resource "adx_table_row_level_security_policy" "%s" {
		database_name = "%s"
		table_name    = adx_table.%s.name
		query         = adx_function.%s.name
		enabled       = true

		allow_mv_without_rls = true
	}
	`, this.basicTable(rtc, tableName), rtc.Label, rtc.DatabaseName, rtc.Label, rtc.Label, rtc.DatabaseName, rtc.Label, rtc.Label)
}
