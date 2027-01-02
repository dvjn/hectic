package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_04_000000_add_handle_to_users_table", Run: addHandleToUsersTable},
	{Name: "2026_12_04_000001_create_workspaces_table", Run: createWorkspacesTable},
	{Name: "2026_12_04_000002_create_projects_table", Run: createProjectsTable},
	{Name: "2026_12_04_000003_create_work_items_table", Run: createWorkItemsTable},
	{Name: "2026_12_06_000000_create_job_runs_table", Run: createJobRunsTable},
	{Name: "2026_12_07_000000_add_type_keys_to_work_items_table", Run: addTypeKeysToWorkItemsTable},
	{Name: "2026_12_08_000000_add_admin_to_users_table", Run: addAdminToUsersTable},
	{Name: "2026_12_08_000001_add_project_access", Run: addProjectAccess},
	{Name: "2026_12_08_000002_create_domain_claims_table", Run: createDomainClaimsTable},
	{Name: "2026_12_08_000003_create_identity_providers_table", Run: createIdentityProvidersTable},
	{Name: "2026_12_09_000000_create_instance_settings_table", Run: createInstanceSettingsTable},
	{Name: "2026_12_15_000000_create_oauth_tables", Run: createOAuthTables},
	{Name: "2026_12_15_000001_add_sso_signed_in_at_to_user_workspace", Run: addSSOSignedInAtToUserWorkspace},
	{Name: "2026_12_21_000000_key_every_work_item", Run: keyEveryWorkItem},
	{Name: "2026_12_22_000000_create_view_positions_table", Run: createViewPositionsTable},
	{Name: "2027_01_01_000000_create_work_item_links_table", Run: createWorkItemLinksTable},
	{Name: "2027_01_02_000000_drop_work_item_links_table", Run: dropWorkItemLinksTable},
	{Name: "2027_01_03_000000_add_icon_to_projects_table", Run: addIconToProjectsTable},
	{Name: "2027_01_04_000000_add_color_to_projects_table", Run: addColorToProjectsTable},
}
