CREATE TABLE "skill_sync_deliveries" (
	"id" text PRIMARY KEY NOT NULL,
	"credential_id" text NOT NULL,
	"user_id" text NOT NULL,
	"workspace_id" text,
	"repo" text NOT NULL,
	"ref" text NOT NULL,
	"commit" text NOT NULL,
	"skill_id" text,
	"status" text NOT NULL,
	"error" text,
	"created_at" timestamp with time zone DEFAULT now() NOT NULL
);
--> statement-breakpoint
ALTER TABLE "skill_sync_deliveries" ADD CONSTRAINT "skill_sync_deliveries_credential_id_skill_sync_credentials_id_fk" FOREIGN KEY ("credential_id") REFERENCES "public"."skill_sync_credentials"("id") ON DELETE cascade ON UPDATE no action;--> statement-breakpoint
ALTER TABLE "skill_sync_deliveries" ADD CONSTRAINT "skill_sync_deliveries_user_id_users_id_fk" FOREIGN KEY ("user_id") REFERENCES "public"."users"("id") ON DELETE cascade ON UPDATE no action;--> statement-breakpoint
ALTER TABLE "skill_sync_deliveries" ADD CONSTRAINT "skill_sync_deliveries_workspace_id_workspaces_id_fk" FOREIGN KEY ("workspace_id") REFERENCES "public"."workspaces"("id") ON DELETE cascade ON UPDATE no action;--> statement-breakpoint
ALTER TABLE "skill_sync_deliveries" ADD CONSTRAINT "skill_sync_deliveries_skill_id_agent_skills_id_fk" FOREIGN KEY ("skill_id") REFERENCES "public"."agent_skills"("id") ON DELETE cascade ON UPDATE no action;--> statement-breakpoint
CREATE UNIQUE INDEX "skill_sync_deliveries_repo_ref_commit_skill_id_unique" ON "skill_sync_deliveries" USING btree ("repo","ref","commit","skill_id");--> statement-breakpoint
CREATE INDEX "skill_sync_deliveries_credential_id_idx" ON "skill_sync_deliveries" USING btree ("credential_id");--> statement-breakpoint
CREATE INDEX "skill_sync_deliveries_user_id_idx" ON "skill_sync_deliveries" USING btree ("user_id");--> statement-breakpoint
CREATE INDEX "skill_sync_deliveries_workspace_id_idx" ON "skill_sync_deliveries" USING btree ("workspace_id");--> statement-breakpoint
CREATE INDEX "skill_sync_deliveries_skill_id_idx" ON "skill_sync_deliveries" USING btree ("skill_id");