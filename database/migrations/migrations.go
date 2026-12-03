package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_03_000001_create_endpoints_table", Run: createEndpointsTable},
	{Name: "2026_12_03_000002_create_webhook_logs_table", Run: createWebhookLogsTable},
	{Name: "2026_12_03_000003_create_delivery_attempts_table", Run: createDeliveryAttemptsTable},
	{Name: "2026_12_03_000004_create_workflow_tables", Run: createWorkflowTables},
}
