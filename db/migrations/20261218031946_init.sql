-- Create "todo" table
CREATE TABLE "todo" (
  "id" bigint NOT NULL GENERATED ALWAYS AS IDENTITY,
  "title" text NOT NULL,
  "done" boolean NOT NULL DEFAULT false,
  "created_at" timestamptz NOT NULL DEFAULT now(),
  "updated_at" timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY ("id"),
  CONSTRAINT "todo_title_not_blank" CHECK (btrim(title) <> ''::text)
);
