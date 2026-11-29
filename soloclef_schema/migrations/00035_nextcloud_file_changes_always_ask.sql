-- +goose Up

-- The owner's decision (2026-11-23): creating a file in a person's
-- Nextcloud and moving one to its bin ask for approval every time, as the
-- contact, calendar and note changes do, whatever is marked "ask first"
-- (soloclef_assistant/nextcloudtools). The settings page no longer lists
-- them (soloclef_api/internal/agentrules, the catalogue), so a mark set
-- before is removed rather than left as a row nothing reads. Only the
-- chat's own tools are meant: a connected app's tool of the same name
-- (connector_id set) is another tool, and its mark stays.
DELETE FROM agent_ask_first_tools
WHERE connector_id IS NULL
  AND tool IN ('create_nextcloud_file', 'trash_nextcloud_file');

-- +goose Down

-- Nothing to put back: which accounts had marked the tools is not kept,
-- and the tools ask every time whatever is marked.
SELECT 1;
