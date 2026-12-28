CREATE TABLE "document_kv" (
	"id" uuid PRIMARY KEY DEFAULT gen_random_uuid() NOT NULL,
	"document_id" varchar(255) NOT NULL,
	"scope" text NOT NULL,
	"user_id" text DEFAULT '' NOT NULL,
	"key" text NOT NULL,
	"value" text NOT NULL,
	"created_at" timestamp with time zone DEFAULT now() NOT NULL,
	"updated_at" timestamp with time zone DEFAULT now() NOT NULL
);
--> statement-breakpoint
ALTER TABLE "document_kv" ADD CONSTRAINT "document_kv_document_id_documents_id_fk" FOREIGN KEY ("document_id") REFERENCES "public"."documents"("id") ON DELETE cascade ON UPDATE no action;--> statement-breakpoint
CREATE UNIQUE INDEX "document_kv_document_id_scope_user_id_key_unique" ON "document_kv" USING btree ("document_id","scope","user_id","key");--> statement-breakpoint
CREATE INDEX "document_kv_document_id_idx" ON "document_kv" USING btree ("document_id");--> statement-breakpoint
CREATE INDEX "document_kv_user_id_scope_idx" ON "document_kv" USING btree ("user_id","scope");